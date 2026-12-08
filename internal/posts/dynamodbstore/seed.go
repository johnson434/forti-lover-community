package dynamodbstore

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/johnson434/forti-lover-community/internal/posts"
)

// InitLocal creates the development table if it does not exist.
func (s *Store) InitLocal(ctx context.Context) error {
	solution, slug := "solution", "slug"
	_, err := s.client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:   &s.table,
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: &solution, AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: &slug, AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: &solution, KeyType: types.KeyTypeHash},
			{AttributeName: &slug, KeyType: types.KeyTypeRange},
		},
	})
	var exists *types.ResourceInUseException
	if err != nil && !errors.As(err, &exists) {
		return err
	}
	return dynamodb.NewTableExistsWaiter(s.client).Wait(
		ctx, &dynamodb.DescribeTableInput{TableName: &s.table}, time.Minute,
	)
}

// Seed inserts the sample posts without overwriting existing edits.
func (s *Store) Seed(ctx context.Context, samples posts.Samples) error {
	for _, post := range samples {
		item, err := attributevalue.MarshalMap(post)
		if err != nil {
			return err
		}
		condition := "attribute_not_exists(#solution)"
		_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
			TableName:                &s.table,
			Item:                     item,
			ConditionExpression:      &condition,
			ExpressionAttributeNames: map[string]string{"#solution": "solution"},
		})
		var exists *types.ConditionalCheckFailedException
		if err != nil && !errors.As(err, &exists) {
			return err
		}
	}
	return nil
}
