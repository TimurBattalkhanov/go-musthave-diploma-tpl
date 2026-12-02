package integration

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/repository"
	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

const defaultPollInterval = 5 * time.Second

type Worker struct {
	client      *resty.Client
	baseURL     string
	interval    time.Duration
	concurrency int
}

func NewWorker(client *resty.Client, baseURL string, concurrency int) *Worker {
	return &Worker{
		client:      client,
		baseURL:     baseURL,
		interval:    defaultPollInterval,
		concurrency: concurrency,
	}
}

func (w *Worker) getAccrualResponse(ctx context.Context, number string, log *zap.SugaredLogger) (*models.AccrualResponse, error) {
	var order models.AccrualResponse
	resp, err := w.client.R().
		SetContext(ctx).
		SetResult(&order).
		Get(w.baseURL + "/api/orders/" + number)

	if err != nil {
		return nil, err
	}
	if resp.StatusCode() == http.StatusOK {
		return &order, nil
	}
	if resp.StatusCode() == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode() == http.StatusTooManyRequests {
		delay := 30 * time.Second
		retryAfter := resp.Header().Get("Retry-After")
		if retry, err := strconv.Atoi(retryAfter); err == nil && retry > 0 {
			delay = time.Duration(retry) * time.Second
		} else {
			log.Warnf("there was an error to identify Retry-After value = %v, err: %v", retryAfter, err)
		}
		return nil, &RateLimitError{RetryAfter: delay}
	}
	return nil, errors.New(resp.Status())
}

func (w *Worker) RunCollector(ctx context.Context, store repository.Storage, log *zap.SugaredLogger, jobs chan []string) {
	defer close(jobs)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			orders, err := store.GetProcessingNumbers(ctx)
			if err != nil {
				log.Errorw("some error happened when getting processing orders", "error", err)
				continue
			}
			select {
			case jobs <- orders:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (w *Worker) RunWorker(ctx context.Context, store repository.Storage, log *zap.SugaredLogger, jobs <-chan []string) {
	for job := range jobs {
		err := w.processBatch(ctx, store, log, job)
		if rateLimit, ok := errors.AsType[*RateLimitError](err); ok {
			log.Warnw("accrual rate limit exceeded, pausing", "retry_after", rateLimit.RetryAfter)
			select {
			case <-time.After(rateLimit.RetryAfter):
			case <-ctx.Done():
				return
			}
		}
	}
}

func (w *Worker) processBatch(ctx context.Context, store repository.Storage, log *zap.SugaredLogger, job []string) error {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(w.concurrency)

	for _, number := range job {
		g.Go(func() error {
			if gctx.Err() != nil {
				return nil
			}
			return w.processOrder(gctx, store, log, number)
		})
	}

	return g.Wait()
}

func (w *Worker) processOrder(ctx context.Context, store repository.Storage, log *zap.SugaredLogger, number string) error {
	order, err := w.getAccrualResponse(ctx, number, log)
	if rateLimit, ok := errors.AsType[*RateLimitError](err); ok {
		return rateLimit
	}
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		log.Errorw("ошибка отправки", "number", number, "error", err)
		return nil
	}
	if order == nil {
		return nil
	}

	switch order.Status {
	case "PROCESSED":
		err = store.UpdateOrderStatusAndBalance(ctx, number, models.MapOrderStatus(order.Status), order.Accrual)
	case "PROCESSING", "INVALID":
		err = store.UpdateOrderStatus(ctx, number, models.MapOrderStatus(order.Status))
	default:
		return nil
	}

	if err != nil {
		log.Errorw("обновление данных по заказу завершилось с ошибкой", "number", number, "error", err)
	}
	return nil
}
