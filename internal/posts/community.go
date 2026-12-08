package posts

import (
	"context"
	"errors"
)

var ErrConflict = errors.New("record already exists or was removed")

type Record struct {
	Partition string `dynamodbav:"solution"`
	ID        string `dynamodbav:"slug"`
	Data      []byte `dynamodbav:"data"`
}

type CommunityStore interface {
	Store
	SavePost(context.Context, Post, bool) error
	DeletePost(context.Context, string, string) error
	Records(context.Context, string) ([]Record, error)
	Record(context.Context, string, string) (Record, bool, error)
	SaveRecord(context.Context, Record, bool) error
}
