package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/johnson434/forti-lover-community/internal/app"
	"github.com/johnson434/forti-lover-community/internal/posts"
	"github.com/johnson434/forti-lover-community/internal/posts/dynamodbstore"
)

func openPosts(ctx context.Context, environment string, seed, demo bool) (posts.Store, error) {
	table, endpoint := os.Getenv("POSTS_TABLE"), os.Getenv("DYNAMODB_ENDPOINT")
	if environment == "prod" && endpoint != "" {
		return nil, errors.New("DYNAMODB_ENDPOINT must be empty in prod")
	}
	if demo {
		address, err := url.Parse(endpoint)
		if environment != "dev" || err != nil || (address.Hostname() != "localhost" && address.Hostname() != "127.0.0.1" && address.Hostname() != "::1") {
			return nil, errors.New("pagination demo requires dev and a loopback DynamoDB endpoint")
		}
	}
	if table == "" {
		if seed || environment == "prod" || endpoint != "" {
			return nil, errors.New("POSTS_TABLE is required")
		}
		return app.SamplePosts()
	}

	store, err := dynamodbstore.New(ctx, table, endpoint)
	if err != nil || !seed {
		return store, err
	}
	samples, err := app.SamplePosts()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if endpoint != "" {
		if err := store.InitLocal(ctx); err != nil {
			return nil, err
		}
	}
	if demo {
		samples = paginationDemo()
	}
	return store, store.Seed(ctx, samples)
}

func paginationDemo() posts.Samples {
	entries := posts.Samples{
		{Solution: "fortigate", Slug: "pagination-demo-notice-a", Category: "guides", NoticeOrder: 2, Title: "[테스트 공지] 2순위", Body: "두 번째 공지입니다."},
		{Solution: "fortigate", Slug: "pagination-demo-notice-b", Category: "guides", NoticeOrder: 1, Title: "[테스트 공지] 1순위", Body: "첫 번째 공지입니다."},
	}
	for number := 1; number <= 13; number++ {
		entries = append(entries, posts.Post{
			Solution: "fortigate", Slug: fmt.Sprintf("pagination-demo-%02d", number), Category: "guides",
			CreatedAt: int64(number),
			Title:     fmt.Sprintf("[페이지 테스트] 일반 글 %02d", number),
			Body:      fmt.Sprintf("페이지와 공지 표시를 확인하기 위한 일반 글 %d번입니다.", number),
		})
	}
	return entries
}
