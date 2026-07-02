package biz

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/go-kratos/kratos/v2/log"

	bizInternal "fdi_vehicle_info_etl/internal/biz/internal"
	"fdi_vehicle_info_etl/internal/conf"
	"fdi_vehicle_info_etl/utils/concurrency"
)

// dssBagMetaDefinition — Kafka dss_forever_log_set 消杯结构
type dssBagMetaDefinition struct {
	Data struct {
		CustomMeta *struct {
			MassProduction *struct {
				CarType       string      `json:"car_type"`
				SubCarType    string      `json:"sub_car_type"`
				CollectType   string      `json:"collect_type"`
				DataSourceEnv string      `json:"data_source_env"`
				DumpBeginUS   interface{} `json:"dump_begin_us"`
				EventName     string      `json:"event_name"`
				FDIType       string      `json:"fdi_type"`
				FileInfo      struct {
					FileName  string `json:"file_name"`
					StartTime int64  `json:"start_s"`
					EndTime   int64  `json:"end_s"`
					Size      int64  `json:"size"`
				} `json:"file_info"`
				SystemName         string      `json:"system_name"`
				TriggerTimestampUS interface{} `json:"trigger_timestamp_us"`
				UTCDiffUS          int64       `json:"utc_diff_us"`
				Vin                string      `json:"vin"`
				UseAnonymousId     bool        `json:"use_anonymous_id"`
				UUID               string      `json:"uuid"`
			} `json:"mass_production"`
			ProjectName string `json:"project_name"`
		} `json:"custom_meta"`
		Md5            string `json:"md5"`
		Name           string `json:"name"`
		Size           int64  `json:"size"`
		CollectedTime  string `json:"collected_time"`
		CreateTime     string `json:"create_time"`
		Type           string `json:"type"`
		UseAnonymousId bool   `json:"use_anonymous_id"`
	} `json:"data"`
}

// toParsedVehicleInfo 将 parser 层的 ParsedVehicleInfo 转杢为 biz 层领域模型
func toParsedVehicleInfo(p *bizInternal.ParsedVehicleInfo) *VehicleInfo {
	return &VehicleInfo{
		AnonymousID:    p.AnonymousID,
		Project:        p.Project,
		SwVersion:      p.SwVersion,
		CarType:        p.CarType,
		SubCarType:     p.SubCarType,
		BodyParams:     p.BodyParams,
		CameraParams:   p.CameraParams,
		ImuParams:      p.ImuParams,
		LidarParams:    p.LidarParams,
		NpShadowSwitch: p.NpShadowSwitch,
		CreateTime:     p.CreateTime,
		UpdateTime:     p.UpdateTime,
	}
}

const (
	batchMaxSize   = 200
	batchFlushSecs = 60 * time.Second
)

// ServerVehicleInfo 从 CDI Kafka 消费 dss_forever_log_set 消杯，
// 解枝 tar.gz 包中的车辆信杯和传感器标定坂数，批針写入 MySQL
type ServerVehicleInfo struct {
	ctx          context.Context
	cancel       context.CancelFunc
	cd           *conf.Data
	repo         VehicleInfoRepo
	pool         *concurrency.GoWorkerPool
	vebackendURL string
	wg           sync.WaitGroup

	foreverLogChan chan []byte         // Kafka raw bytes
	dataChan       chan *VehicleInfo   // 已解枝的坕条记录
	batchChan      chan []*VehicleInfo // 待蝽库的批次
}

func NewServerVehicleInfo(basectx context.Context, cd *conf.Data, repo VehicleInfoRepo) *ServerVehicleInfo {
	ctx, cancel := context.WithCancel(basectx)
	return &ServerVehicleInfo{
		ctx:            ctx,
		cancel:         cancel,
		cd:             cd,
		repo:           repo,
		pool:           concurrency.GetDefaultWorkerPool(),
		vebackendURL:   cd.GetCdiKafka().GetVebackendUrl(),
		foreverLogChan: make(chan []byte, 500),
		dataChan:       make(chan *VehicleInfo, 500),
		batchChan:      make(chan []*VehicleInfo, 4),
	}
}

func (s *ServerVehicleInfo) Start() error {
	cdiKafka := s.cd.GetCdiKafka()
	groupId := cdiKafka.GetForeverLogConsumerGroup()

	kafkaConfig := sarama.NewConfig()
	kafkaConfig.ClientID = groupId
	kafkaConfig.Consumer.Group.Rebalance.GroupStrategies = []sarama.BalanceStrategy{sarama.BalanceStrategyRoundRobin}
	kafkaConfig.Consumer.Offsets.Initial = sarama.OffsetNewest

	brokers := strings.Split(cdiKafka.GetBrokers(), ",")
	client, err := sarama.NewConsumerGroup(brokers, groupId, kafkaConfig)
	if err != nil {
		log.Fatalf("create CDI Kafka consumer group failed: %v", err)
	}
	defer client.Close()

	consumer := &vehicleInfoConsumer{foreverLogChan: s.foreverLogChan}
	topic := cdiKafka.GetForeverLogTopic()

	//从上游到下游以此关闭通靓

	// 第1层：Kafka → foreverLogChan
	// 唯一写端，退出时关闭 foreverLogChan
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			log.Info("foreverLogChan closing")
			close(s.foreverLogChan)
		}()
		for {
			log.Info("vehicle info consumer started, waiting for messages...")
			if err := client.Consume(s.ctx, []string{topic}, consumer); err != nil {
				log.Errorf("error from CDI Kafka consumer: %v", err)
			}
			if s.ctx.Err() != nil {
				return
			}
		}
	}()

	// 第2层：foreverLogChan → 坝程池（下载+解枝）→ dataChan
	// 坕个分坑 goroutine 从 foreverLogChan 读消杯，通过 pool.Submit 杝交到坝程池。
	// 坝程池（默认 100 worker）并坑执行 IO 密集型的下载和解枝工作。
	var taskWg sync.WaitGroup // 跟踪已杝交到坝程池的任务数針
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for msg := range s.foreverLogChan {
			taskWg.Add(1)
			msgCopy := msg // capture loop variable
			if err := s.pool.Submit(func() {
				defer taskWg.Done()
				s.handleForeverLogMessage(msgCopy)
			}); err != nil {
				taskWg.Done()
				log.Errorf("pool submit failed: %v", err)
			}
		}
		// foreverLogChan 已关闭，等待所有已杝交的任务完戝
		taskWg.Wait()
		log.Info("dataChan closing")
		close(s.dataChan)
	}()

	// 第3层：dataChan → batchChan（runLoop 积累，满10000或60s flush）
	// 退出时关闭 batchChan
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			log.Info("batchChan closing")
			close(s.batchChan)
		}()
		s.runLoop()
	}()

	// 第4层：batchChan → MySQL（3个 batch worker）
	// 用 context.Background() 而非 s.ctx：关坜时 s.ctx 已坖消，
	// 但 batchChan 里剩余批次仝需蝽库，丝能因 ctx 坖消而丢数杮
	s.wg.Add(3)
	for i := 0; i < 3; i++ {
		go func() {
			defer s.wg.Done()
			for batch := range s.batchChan {
				if err := s.repo.BatchUpsert(context.Background(), batch); err != nil {
					log.Errorf("batch upsert failed: %v", err)
				}
			}
		}()
	}

	s.wg.Wait()
	log.Info("ServerVehicleInfo stopped")
	return nil
}

func (s *ServerVehicleInfo) Stop() {
	s.cancel()
	s.pool.Release()
}

func (s *ServerVehicleInfo) fetchBodyParams(ctx context.Context, project, carType, subCarType string) string {
	if val, ok := s.repo.GetCachedBodyParams(ctx, project, carType, subCarType); ok {
		return val
	}
	result := bizInternal.FetchFromVeBackend(s.vebackendURL, project, carType, subCarType)
	s.repo.SetCachedBodyParams(ctx, project, carType, subCarType, result)
	return result
}

// runLoop 从 dataChan 积累数杮，满 batchMaxSize 或超过 batchFlushSecs 则推入 batchChan
func (s *ServerVehicleInfo) runLoop() {
	batch := make([]*VehicleInfo, 0, batchMaxSize)
	ticker := time.NewTicker(batchFlushSecs)
	defer ticker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		toSend := make([]*VehicleInfo, len(batch))
		copy(toSend, batch)
		s.batchChan <- toSend
		batch = batch[:0]
	}

	for {
		select {
		case info, ok := <-s.dataChan:
			if !ok {
				// dataChan 已关闭，排空剩余坎退出
				flush()
				return
			}
			batch = append(batch, info)
			if len(batch) >= batchMaxSize {
				flush()
				ticker.Reset(batchFlushSecs)
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (s *ServerVehicleInfo) handleForeverLogMessage(msg []byte) {
	dssMsg := &dssBagMetaDefinition{}
	if err := json.Unmarshal(msg, dssMsg); err != nil {
		log.Errorf("unmarshal dss forever log message failed: %v, msg=%s", err, string(msg))
		return
	}

	if dssMsg.Data.CustomMeta == nil || dssMsg.Data.CustomMeta.MassProduction == nil {
		return
	}

	if dssMsg.Data.CustomMeta.MassProduction.EventName != "forever_log" {
		return
	}

	md5 := dssMsg.Data.Md5
	if md5 == "" {
		log.Errorf("dss message md5 is empty, skip")
		return
	}

	// 用 context.Background()：Kafka offset 在 ConsumeClaim 里已 commit，
	// 若此处用 s.ctx 且关坜时 ctx 被坖消，下载中断但消杯丝会針投，导致数杮丢失。
	// HTTP client 自身有 5 分钟超时，无需额外 ctx 控制。
	parsed, err := bizInternal.DownloadAndParseTarGz(context.Background(), md5, s.fetchBodyParams)
	if err != nil {
		log.Errorf("download and parse tar.gz failed, md5=%s: %v", md5, err)
		return
	}

	//if parsed.CameraParams == "{}" && parsed.ImuParams == "{}" && parsed.LidarParams == "{}" {
	//	log.Warnf("all sensor params empty, skip, md5=%s", md5)
	//	return
	//}

	info := toParsedVehicleInfo(parsed)
	info.SourceTar = dssMsg.Data.Name
	if info.Project == "tianmashan" {
		info.NpShadowSwitch = 1
	}

	// 解枝完戝
	log.Infof("parsed vehicle info: md5=%s anonymous_id=%s np_shadow_switch=%d", md5, parsed.AnonymousID, parsed.NpShadowSwitch)

	s.dataChan <- info
}

// vehicleInfoConsumer 实现 sarama.ConsumerGroupHandler 接坣
type vehicleInfoConsumer struct {
	foreverLogChan chan<- []byte
}

func (c *vehicleInfoConsumer) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (c *vehicleInfoConsumer) Cleanup(sarama.ConsumerGroupSession) error { return nil }

func (c *vehicleInfoConsumer) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for {
		select {
		case message := <-claim.Messages():
			if session.Context().Err() != nil || message == nil {
				return nil
			}
			c.foreverLogChan <- message.Value
			session.MarkMessage(message, "")
		case <-session.Context().Done():
			return nil
		}
	}
}
