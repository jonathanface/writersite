package api

import (
	"context"
	"jonathanface/models"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

type ddbAPI interface {
	Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
}

var newDynamoClientFn = newDynamoClient

func newDynamoClient() (ddbAPI, error) {
	currentMode := models.AppMode(strings.ToLower(os.Getenv("MODE")))
	if currentMode != models.ModeProduction && currentMode != models.ModeStaging {
		_ = godotenv.Load()
	}

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	awsCfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(region))
	if err != nil {
		return nil, err
	}
	awsCfg.RetryMaxAttempts = 5

	return dynamodb.NewFromConfig(awsCfg), nil
}

func internalError(c *gin.Context, where string, err error) {
	log.Printf("%s: %v", where, err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"ok": false, "error": "internal error"})
}

func GetNews(c *gin.Context) {
	ctx := c.Request.Context()

	ddb, err := newDynamoClientFn()
	if err != nil {
		internalError(c, "news: client init", err)
		return
	}

	table := os.Getenv("NEWS_TABLE")
	if table == "" {
		table = "jonathanface_news"
	}

	out, err := ddb.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(table),
		KeyConditionExpression: aws.String("id = :id"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":id": &types.AttributeValueMemberS{Value: "news"},
		},
		ScanIndexForward: aws.Bool(false),
	})
	if err != nil {
		internalError(c, "news: query", err)
		return
	}

	var newsEntries []models.News
	if err := attributevalue.UnmarshalListOfMaps(out.Items, &newsEntries); err != nil {
		internalError(c, "news: unmarshal", err)
		return
	}

	c.JSON(http.StatusOK, newsEntries)
}

func GetBooks(c *gin.Context) {
	ctx := c.Request.Context()

	ddb, err := newDynamoClientFn()
	if err != nil {
		internalError(c, "books: client init", err)
		return
	}

	table := os.Getenv("BOOKS_TABLE")
	if table == "" {
		table = "jonathanface_books2"
	}

	out, err := ddb.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(table),
		KeyConditionExpression: aws.String("id = :id"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":id": &types.AttributeValueMemberS{Value: "books"},
		},
		ScanIndexForward: aws.Bool(false),
	})
	if err != nil {
		internalError(c, "books: query", err)
		return
	}

	var bookEntries []models.Book
	if err := attributevalue.UnmarshalListOfMaps(out.Items, &bookEntries); err != nil {
		internalError(c, "books: unmarshal", err)
		return
	}

	c.JSON(http.StatusOK, bookEntries)
}
