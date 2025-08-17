package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const BATCH_SIZE = 100 // Number of rows per batch

// Input struct for the Lambda function
type Input struct {
	Bucket string `json:"bucket"`
	Key    string `json:"key"`
}

// Batch struct to define a chunk of the CSV
type Batch struct {
	Bucket    string `json:"bucket"`
	Key       string `json:"key"`
	BatchNum  int    `json:"batchNum"`
	StartIndex int    `json:"startIndex"` // 0-based index of the first row in this batch
	EndIndex   int    `json:"endIndex"`   // 0-based index of the last row in this batch
}

// Output struct for the Lambda function
type Output struct {
	Batches []Batch `json:"batches"`
}

func Handler(ctx context.Context, input Input) (Output, error) {
	log.Printf("Received input: %+v\n", input)

	// Load AWS SDK config
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return Output{}, fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create S3 client and downloader
	s3Client := s3.NewFromConfig(cfg)
	downloader := manager.NewDownloader(s3Client)

	// Download the CSV file
	buffer := manager.NewWriteAtBuffer([]byte{})
	_, err = downloader.Download(ctx, buffer, &s3.GetObjectInput{
		Bucket: &input.Bucket,
		Key:    &input.Key,
	})
	if err != nil {
		return Output{}, fmt.Errorf("failed to download file %s/%s: %w", input.Bucket, input.Key, err)
	}

	// Read CSV content
	r := csv.NewReader(bytes.NewReader(buffer.Bytes()))
	// Assuming the first row is a header and should not be processed as data
	header, err := r.Read()
	if err != nil {
		return Output{}, fmt.Errorf("failed to read CSV header: %w", err)
	}
	log.Printf("CSV Header: %v\n", header)

	var allRecords [][]string
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Output{}, fmt.Errorf("failed to read CSV record: %w", err)
		}
		allRecords = append(allRecords, record)
	}

	log.Printf("Total records (excluding header): %d\n", len(allRecords))

	var batches []Batch
	for i := 0; i < len(allRecords); i += BATCH_SIZE {
		startIndex := i
		endIndex := i + BATCH_SIZE - 1
		if endIndex >= len(allRecords) {
			endIndex = len(allRecords) - 1
		}

		batches = append(batches, Batch{
			Bucket:    input.Bucket,
			Key:       input.Key,
			BatchNum:  len(batches) + 1,
			StartIndex: startIndex,
			EndIndex:   endIndex,
		})
	}

	log.Printf("Generated %d batches\n", len(batches))

	return Output{
		Batches: batches,
	},
	
}

func main() {
	lambda.Start(Handler)
}