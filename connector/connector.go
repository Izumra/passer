package connector

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"example.com/passer/example.com/passer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const maxMsgSize = 64 << 20

func dialOptions() []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxMsgSize),
			grpc.MaxCallSendMsgSize(maxMsgSize),
		),
	}
}

type Client struct {
	address        string
	logger         *slog.Logger
	connection     *grpc.ClientConn
	state          string
	tries          int
	maxTries       int
	lastFailureTry time.Time
	resetTimeout   time.Duration
	mu             sync.Mutex
}

func NewClient(
	ctx context.Context,
	logger *slog.Logger,
	address string,
) *Client {
	cc := new(Client)
	cc.address = address
	cc.maxTries = 5
	cc.resetTimeout = time.Minute * 3
	cc.logger = logger

	connection, err := grpc.NewClient(address, dialOptions()...)
	if err != nil {
		logger.Error(
			"Не удалось подключиться к микросервису из client",
			slog.Any("причина", err),
		)

		cc.state = "open"

		return cc
	}

	cc.connection = connection
	cc.state = "closed"

	return cc
}

func (c *Client) checkConnection(ctx context.Context) error {
	ErrServiceNotAvailable := fmt.Errorf(
		"Невозможно установить соединение с grpc клиентом (address=%s)",
		c.address,
	)
	c.mu.Lock()
	defer c.mu.Unlock()

	switch c.state {
	case "closed":
		return nil
	case "open":
		if time.Since(c.lastFailureTry) > c.resetTimeout {
			c.state = "half-open"
		} else {
			return ErrServiceNotAvailable
		}
	}

	connection, err := grpc.NewClient(c.address, dialOptions()...)
	if err != nil {
		c.tries++
		c.lastFailureTry = time.Now()

		c.logger.Error(
			"Не удалось подключиться к микросервису",
			slog.Any("причина", err),
			slog.Int("попытка", c.tries),
		)

		if c.tries == c.maxTries {
			c.state = "open"
			c.tries = 0
		}

		return ErrServiceNotAvailable
	}

	c.connection = connection
	c.state = "closed"
	c.tries = 0

	return nil
}

func (c *Client) CloseConn() {
	c.mu.Lock()
	c.connection.Close()
	c.mu.Unlock()
}

func (c *Client) PasserClient(ctx context.Context) passer.PasserClient {
	if err := c.checkConnection(ctx); err != nil {
		return nil
	}

	return passer.NewPasserClient(c.connection)
}
