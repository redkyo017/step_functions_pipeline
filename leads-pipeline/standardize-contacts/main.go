package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	openai "github.com/sashabaranov/go-openai"
)

// Batch struct (same as in prepare-batches)
type Batch struct {
	Bucket    string `json:"bucket"`
	Key       string `json:"key"`
	BatchNum  int    `json:"batchNum"`
	StartIndex int    `json:"startIndex"`
	EndIndex   int    `json:"endIndex"`
}

// Contact struct for standardized output
type Contact struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Company   string `json:"company"`
	Phone     string `json:"phone"`
	// Add other fields as needed
}

func Handler(ctx context.Context, batch Batch) ([]Contact, error) {
	log.Printf("Processing batch: %+v\n", batch)

	// Load AWS SDK config
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create S3 client and downloader
	s3Client := s3.NewFromConfig(cfg)
	downloader := manager.NewDownloader(s3Client)

	// Download the CSV file
	buffer := manager.NewWriteAtBuffer([]byte{})
	_, err = downloader.Download(ctx, buffer, &s3.GetObjectInput{
		Bucket: &batch.Bucket,
		Key:    &batch.Key,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download file %s/%s: %w", batch.Bucket, batch.Key, err)
	}

	// Read CSV content
	r := csv.NewReader(bytes.NewReader(buffer.Bytes()))
	// Skip header
	_, err = r.Read()
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("failed to read CSV header: %w", err)
	}

	var allRecords [][]string
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read CSV record: %w", err)
		}
		allRecords = append(allRecords, record)
	}

	// Extract records for this specific batch
	batchRecords := allRecords[batch.StartIndex : batch.EndIndex+1]
	log.Printf("Processing %d records in this batch\n", len(batchRecords))

	// Initialize OpenAI client
	openAIAPIKey := os.Getenv("OPENAI_API_KEY")
	if openAIAPIKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY environment variable not set")
	}
	openAIClient := openai.NewClient(openAIAPIKey)

	var standardizedContacts []Contact
	for i, record := range batchRecords {
		// Simple prompt for demonstration. In a real scenario, you'd provide more context
		// and potentially a few-shot example.
		prompt := fmt.Sprintf("Standardize the following contact information into a JSON object with fields: firstName, lastName, email, company, phone. If a field is missing, use an empty string. Input: %s", strings.Join(record, ", "))

		resp, err := openAIClient.CreateChatCompletion(
			ctx,
			openai.ChatCompletionRequest{
				Model: openai.GPT3Dot5Turbo, // Or a more capable model like GPT4
				Messages: []openai.ChatCompletionMessage{
					{
						Role:    openai.ChatMessageRoleSystem,
						Content: "You are a helpful assistant that extracts and standardizes contact information into a JSON format.",
					},
					{
						Role:    openai.ChatMessageRoleUser,
						Content: prompt,
					},
				},
				ResponseFormat: &openai.ChatCompletionResponseFormat{
					Type: openai.ChatCompletionResponseFormatTypeJSONObject,
				},
			},
		)

		if err != nil {
			log.Printf("OpenAI API call failed for record %d: %v\n", i, err)
			// Depending on requirements, you might skip this record or return an error
			continue
		}

		var contact Contact
		// Assuming OpenAI returns a valid JSON string in the first choice's message content
		err = json.Unmarshal([]byte(resp.Choices[0].Message.Content), &contact)
		if err != nil {
			log.Printf("Failed to unmarshal OpenAI response for record %d: %v, Response: %s\n", i, err, resp.Choices[0].Message.Content)
			continue
		}
		standardizedContacts = append(standardizedContacts, contact)
	}

	log.Printf("Standardized %d contacts in this batch\n", len(standardizedContacts))
	return standardizedContacts, nil
}

func main() {
	lambda.Start(Handler)
}