package internal

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

// BagMeta — tar 包中 meta 文件的 JSON 结构
type BagMeta struct {
	CarType        string `json:"car_type"`
	SubCarType     string `json:"sub_car_type"`
	CollectType    string `json:"collect_type"`
	DataSourceEnv  string `json:"data_source_env"`
	DumpBeginUS    int64  `json:"dump_begin_us"`
	EventName      string `json:"event_name"`
	FdiType        string `json:"fdi_type"`
	MafInterface   string `json:"maf_interface"`
	Priority       string `json:"priority"`
	Project        string `json:"project"`
	SystemName     string `json:"system_name"`
	UseAnonymousID bool   `json:"use_anonymous_id"`
	UtcDiffUS      int64  `json:"utc_diff_us"`
	UUID           string `json:"uuid"`
	VIN            string `json:"vin"`
}

// ParsedVehicleInfo 解析结果，由调用方转换为领域模型
type ParsedVehicleInfo struct {
	AnonymousID    string
	Project        string
	SwVersion      string
	CarType        string
	SubCarType     string
	BodyParams     string
	CameraParams   string
	ImuParams      string
	LidarParams    string
	NpShadowSwitch int32 // 0/1 来自文件字段，2 表示字段不存在
	CreateTime     time.Time
	UpdateTime     time.Time
}

const (
	CdiUrl       = "https://data.momenta.works/api/v2/data/uri?id="
	CdiUrlSuffix = "&https=1"
	CdiAuthToken = "7992b1b9-aaad-4d81-85de-4ef13fb5ff19"

	MetaFileName = "meta"
)

// DownloadAndParseTarGz 从 CDI 下载 tar.gz 包，解析出车辆元信息和传感器标定参数
func DownloadAndParseTarGz(ctx context.Context, md5 string, getBodyParams func(ctx context.Context, project, carType, subCarType string) string) (*ParsedVehicleInfo, error) {
	// 1. 下载 tar.gz
	body, err := downloadFromCDI(ctx, md5)
	if err != nil {
		return nil, fmt.Errorf("download from CDI failed, md5=%s: %w", md5, err)
	}
	defer body.Close()

	// 2. 创建 gzip reader
	gzReader, err := gzip.NewReader(body)
	if err != nil {
		return nil, fmt.Errorf("create gzip reader failed, md5=%s: %w", md5, err)
	}
	defer gzReader.Close()

	// 3. 遍历 tar 文件，提取 meta、camera、imu、lidar
	tarReader := tar.NewReader(gzReader)

	var meta *BagMeta
	cameraParams := make(map[string]string) // sensor_name -> yaml_content
	lidarParams := make(map[string]string)  // sensor_name -> yaml_content
	var imuParams string
	var npShadowSwitch int32 = 2 // 默认 2，表示字段不存在

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("tar reader next failed, md5=%s: %w", md5, err)
		}

		if header.FileInfo().IsDir() {
			continue
		}

		// 去掉路径前缀 "./"
		fileName := strings.TrimPrefix(header.Name, "./")

		// cfdi_fis_forever.log.* 需要在跳过 log 文件之前单独处理
		if strings.HasPrefix(fileName, "cfdi_fis_forever.log") {
			val, err := parseFisNpShadowSwitch(tarReader, fileName)
			if err != nil {
				log.Errorf("parse cfdi_fis_forever log failed, md5=%s: %v", md5, err)
			} else {
				npShadowSwitch = val
			}
			continue
		}

		// 跳过含 "log" 的文件（日志文件无需解析）
		if strings.Contains(fileName, "log") {
			continue
		}

		switch {
		case fileName == MetaFileName:
			meta, err = parseMeta(tarReader)
			if err != nil {
				log.Errorf("parse meta failed, md5=%s: %v", md5, err)
			}

		case strings.HasPrefix(fileName, "camera_"):
			sensorName := extractSensorName(fileName)
			content, err := readAuto(tarReader, fileName)
			if err != nil {
				log.Errorf("read camera file %s failed, md5=%s: %v", fileName, md5, err)
				continue
			}
			cameraParams[sensorName] = content

		case fileName == "imu.yaml" || fileName == "imu.yaml.gz":
			content, err := readAuto(tarReader, fileName)
			if err != nil {
				log.Errorf("read imu file failed, md5=%s: %v", md5, err)
				continue
			}
			imuParams = content

		case strings.HasPrefix(fileName, "lidar_"):
			sensorName := extractSensorName(fileName)
			content, err := readAuto(tarReader, fileName)
			if err != nil {
				log.Errorf("read lidar file %s failed, md5=%s: %v", fileName, md5, err)
				continue
			}
			lidarParams[sensorName] = content
		}
	}

	if meta == nil {
		return nil, fmt.Errorf("meta file not found in tar, md5=%s", md5)
	}

	// 4. 获取车身参数
	bodyParams := getBodyParams(ctx, meta.Project, meta.CarType, meta.SubCarType)

	// 5. 组装 VehicleInfo
	vehicleInfo, err := assembleVehicleInfo(meta, cameraParams, imuParams, lidarParams, bodyParams, npShadowSwitch)
	if err != nil {
		return nil, fmt.Errorf("assemble vehicle info failed, md5=%s: %w", md5, err)
	}

	return vehicleInfo, nil
}

// downloadFromCDI 通过 CDI API 下载指定 md5 的 tar.gz 包
func downloadFromCDI(ctx context.Context, md5 string) (io.ReadCloser, error) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Minute,
	}

	url := CdiUrl + md5 + CdiUrlSuffix
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request failed: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", CdiAuthToken)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("CDI API returned status %d", resp.StatusCode)
	}

	return resp.Body, nil
}

// maxFileSize 单个文件最大读取大小（10MB），防止异常大文件导致 OOM
const maxFileSize = 10 << 20

// limitedReadAll 带大小限制的读取，超过 maxFileSize 返回错误
func limitedReadAll(reader io.Reader) ([]byte, error) {
	limited := io.LimitReader(reader, maxFileSize+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("file exceeds max size %dMB", maxFileSize>>20)
	}
	return data, nil
}

// parseMeta 解析 tar 包中的 meta 文件为 BagMeta 结构体
func parseMeta(reader io.Reader) (*BagMeta, error) {
	body, err := limitedReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read meta file failed: %w", err)
	}

	var meta BagMeta
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("unmarshal meta failed: %w", err)
	}

	return &meta, nil
}

// isGzipFile 检测数据是否为 gzip 格式（通过魔数 0x1f 0x8b 判断）
func isGzipFile(data []byte) bool {
	return len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b
}

// readAuto 根据文件名后缀和魔数自动选择读取方式（检测 gzip 压缩并自动解压）
func readAuto(reader io.Reader, fileName string) (string, error) {
	// 先读取所有数据到内存
	data, err := limitedReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("read data failed: %w", err)
	}

	// 根据文件名后缀或 gzip 魔数判断是否需要解压
	if strings.HasSuffix(fileName, ".gz") || isGzipFile(data) {
		gzReader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return "", fmt.Errorf("create gzip reader failed: %w", err)
		}
		defer gzReader.Close()
		content, err := limitedReadAll(gzReader)
		if err != nil {
			return "", fmt.Errorf("read gzipped content failed: %w", err)
		}
		return string(content), nil
	}

	return string(data), nil
}

// extractSensorName 从文件名中提取传感器名称，去掉类型前缀和后缀
// 例如 "camera_front_far.yaml.gz" -> "front_far"
// 例如 "lidar_top.yaml.gz" -> "top"
func extractSensorName(fileName string) string {
	name := strings.TrimSuffix(fileName, ".yaml.gz")
	name = strings.TrimSuffix(name, ".yaml")
	for _, prefix := range []string{"camera_", "lidar_"} {
		name = strings.TrimPrefix(name, prefix)
	}
	return name
}

// FetchFromVeBackend 从 VeBackend 接口获取车身参数，失败时返回 "{}"
func FetchFromVeBackend(vebackendURL, project, carType, subCarType string) string {

	params := url.Values{}
	if project != "" {
		params.Set("project_type", project)
	}
	if carType != "" {
		params.Set("vehicle_type", carType)
	}
	if subCarType != "" {
		params.Set("vehicle_subtype", subCarType)
	}

	reqURL := vebackendURL + "?" + params.Encode()
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(reqURL)
	if err != nil {
		log.Warnf("fetchBodyParams failed, url=%s: %v", reqURL, err)
		return "{}"
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Warnf("fetchBodyParams non-200, url=%s, status=%d", reqURL, resp.StatusCode)
		return "{}"
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Warnf("fetchBodyParams read body failed: %v", err)
		return "{}"
	}

	var result struct {
		StatusCode int             `json:"status_code"`
		Data       json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return string(body)
	}
	if result.StatusCode != 1 {
		log.Warnf("fetchBodyParams status_code=%d, project=%s, car_type=%s, sub_car_type=%s",
			result.StatusCode, project, carType, subCarType)
		return "{}"
	}
	log.Infof("fetchBodyParams success, project=%s, car_type=%s, sub_car_type=%s,data=%v",
		project, carType, subCarType, string(result.Data))
	return string(result.Data)
}

// parseFisNpShadowSwitch 从 cfdi_fis_forever.log.* 文件中提取 np_shadow_switch 值。
// 规则：字段值为 0 → 0，为 1 → 1，字段缺失 || 默认 → 2。
// 文件中可能有多条日志，取最后一条有效值。
func parseFisNpShadowSwitch(reader io.Reader, fileName string) (int32, error) {
	content, err := readAuto(reader, fileName)
	if err != nil {
		return 2, fmt.Errorf("read fis forever log failed: %w", err)
	}

	result := int32(2)
	var jsonBuf strings.Builder

	tryParse := func() {
		if jsonBuf.Len() == 0 {
			return
		}
		if v, ok := extractNpShadowSwitch(jsonBuf.String()); ok {
			result = v
		}
		jsonBuf.Reset()
	}

	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "[fdi_statistics]") {
			tryParse()
			continue
		}
		jsonBuf.WriteString(line)
		jsonBuf.WriteByte('\n')
	}
	tryParse()

	return result, nil
}

// extractNpShadowSwitch 从 JSON 字符串中提取 np_shadow_switch。
// 返回 (值, true) 表示 JSON 解析成功；字段缺失时值为 2。
func extractNpShadowSwitch(s string) (int32, bool) {
	var msg struct {
		NpShadowSwitch *int32 `json:"np_shadow_switch"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(s)), &msg); err != nil {
		return 2, false
	}
	if msg.NpShadowSwitch == nil {
		return 2, true
	}
	return *msg.NpShadowSwitch, true
}

// nullToEmpty 将字符串 "NULL" 转为空字符串
func nullToEmpty(s string) string {
	if s == "NULL" {
		return ""
	}
	return s
}

// assembleVehicleInfo 将解析出的元数据和传感器参数组装为 VehicleInfo 结构体
func assembleVehicleInfo(meta *BagMeta,
	cameraParams map[string]string, imuParams string, lidarParams map[string]string,
	bodyParams string, npShadowSwitch int32) (*ParsedVehicleInfo, error) {

	// camera 参数序列化为 JSON
	cameraJSON := "{}"
	if len(cameraParams) > 0 {
		bytes, err := json.Marshal(cameraParams)
		if err != nil {
			return nil, fmt.Errorf("marshal camera params failed: %w", err)
		}
		cameraJSON = string(bytes)
	}

	// imu 参数：如果为空则用空 JSON 对象
	imuJSON := "{}"
	if imuParams != "" {
		// 将 imu 内容包装为 JSON 字符串
		bytes, err := json.Marshal(map[string]string{"imu": imuParams})
		if err != nil {
			return nil, fmt.Errorf("marshal imu params failed: %w", err)
		}
		imuJSON = string(bytes)
	}

	// lidar 参数序列化为 JSON
	lidarJSON := "{}"
	if len(lidarParams) > 0 {
		bytes, err := json.Marshal(lidarParams)
		if err != nil {
			return nil, fmt.Errorf("marshal lidar params failed: %w", err)
		}
		lidarJSON = string(bytes)
	}

	now := time.Now()
	return &ParsedVehicleInfo{
		AnonymousID:    meta.VIN,
		Project:        nullToEmpty(meta.Project),
		CarType:        nullToEmpty(meta.CarType),
		SubCarType:     nullToEmpty(meta.SubCarType),
		SwVersion:      nullToEmpty(meta.SystemName),
		BodyParams:     bodyParams,
		CameraParams:   cameraJSON,
		ImuParams:      imuJSON,
		LidarParams:    lidarJSON,
		NpShadowSwitch: npShadowSwitch,
		CreateTime:     now,
		UpdateTime:     now,
	}, nil
}
