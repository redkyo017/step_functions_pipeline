package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Contact struct (same as in standardize-contacts)
type Contact struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Company   string `json:"company"`
	Phone     string `json:"phone"`
}

// DynamoDB item representation
type ContactItem struct {
	Email     string `dynamodbav:"email"`
	FirstName string `dynamodbav:"firstName"`
	LastName  string `dynamodbav:"lastName"`
	Company   string `dynamodbav:"company"`
	Phone     string `dynamodbav:"phone"`
}

func Handler(ctx context.Context, contacts []Contact) ([]Contact, error) {
	log.Printf("Received %d contacts for deduplication.\n", len(contacts))

	tableName := os.Getenv("DYNAMODB_TABLE_NAME")
	if tableName == "" {
		return nil, fmt.Errorf("DYNAMODB_TABLE_NAME environment variable not set")
	}

	// Load AWS SDK config
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create DynamoDB client
	dbClient := dynamodb.NewFromConfig(cfg)

	var uniqueContacts []Contact
	for _, contact := range contacts {
		if contact.Email == "" {
			log.Printf("Skipping contact due to empty email: %+v\n", contact)
			continue
		}

		// Prepare item for DynamoDB
		item := map[string]types.AttributeValue{
			"email":     &types.AttributeValueMemberS{Value: contact.Email},
			"firstName": &types.AttributeValueMemberS{Value: contact.FirstName},
			"lastName":  &types.AttributeValueMemberS{Value: contact.LastName},
			"company":   &types.AttributeValueMemberS{Value: contact.Company},
			"phone":     &types.AttributeValueMemberS{Value: contact.Phone},
		}

		// Attempt to put item, but only if email does not already exist
		putItemInput := &dynamodb.PutItemInput{
			TableName:           aws.String(tableName),
			Item:                item,
			ConditionExpression: aws.String("attribute_not_exists(email)"), // Ensure uniqueness by email
		}

		_, err := dbClient.PutItem(ctx, putItemInput)
		if err != nil {
			if _, ok := err.(*types.ConditionalCheckFailedException); ok {
				log.Printf("Contact with email %s already exists, skipping.\n", contact.Email)
			} else {
				log.Printf("Failed to put item for email %s: %v\n", contact.Email, err)
				// Depending on requirements, you might return an error or continue
			}
		} else {
			log.Printf("Successfully added unique contact: %s\n", contact.Email)
			uniqueContacts = append(uniqueContacts, contact)
		}
	}

	log.Printf("Deduplication complete. Found %d unique contacts.\n", len(uniqueContacts))
	return uniqueContacts, nil
}

func main() {
	lambda.Start(Handler)
}