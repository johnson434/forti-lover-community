package dynamodbstore

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/johnson434/forti-lover-community/internal/posts"
)

func (s *Store) SavePost(ctx context.Context, post posts.Post, create bool) error {
	condition := "attribute_exists(#pk) AND attribute_not_exists(deleted)"
	if create {
		condition = "attribute_not_exists(#pk)"
	}
	return s.save(ctx, post, condition)
}

func (s *Store) SaveRecord(ctx context.Context, record posts.Record, create bool) error {
	var condition string
	if create {
		condition = "attribute_not_exists(#pk)"
	}
	return s.save(ctx, record, condition)
}

func (s *Store) save(ctx context.Context, item any, condition string) error {
	values, err := attributevalue.MarshalMap(item)
	if err != nil {
		return err
	}
	input := &dynamodb.PutItemInput{TableName: &s.table, Item: values}
	if condition != "" {
		input.ConditionExpression = &condition
		input.ExpressionAttributeNames = map[string]string{"#pk": "solution"}
	}
	_, err = s.client.PutItem(ctx, input)
	var conflict *types.ConditionalCheckFailedException
	if errors.As(err, &conflict) {
		return posts.ErrConflict
	}
	return err
}

func (s *Store) Record(ctx context.Context, partition, id string) (posts.Record, bool, error) {
	consistent := true
	output, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: &s.table, ConsistentRead: &consistent,
		Key: map[string]types.AttributeValue{
			"solution": &types.AttributeValueMemberS{Value: partition},
			"slug":     &types.AttributeValueMemberS{Value: id},
		},
	})
	if err != nil || len(output.Item) == 0 {
		return posts.Record{}, false, err
	}
	var record posts.Record
	err = attributevalue.UnmarshalMap(output.Item, &record)
	return record, err == nil, err
}

func (s *Store) Records(ctx context.Context, partition string) ([]posts.Record, error) {
	condition := "#pk = :pk"
	consistent := true
	pager := dynamodb.NewQueryPaginator(s.client, &dynamodb.QueryInput{
		TableName: &s.table, KeyConditionExpression: &condition, ConsistentRead: &consistent,
		ExpressionAttributeNames:  map[string]string{"#pk": "solution"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":pk": &types.AttributeValueMemberS{Value: partition}},
	})
	var records []posts.Record
	for pager.HasMorePages() {
		result, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		var batch []posts.Record
		if err := attributevalue.UnmarshalListOfMaps(result.Items, &batch); err != nil {
			return nil, err
		}
		records = append(records, batch...)
	}
	return records, nil
}

func (s *Store) DeletePost(ctx context.Context, solution, slug string) error {
	return s.save(ctx, posts.Post{Solution: solution, Slug: slug, Deleted: true},
		"attribute_exists(#pk) AND attribute_not_exists(deleted)")
}
