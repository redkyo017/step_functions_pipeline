package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Contact struct (same as in standardize-contacts and deduplicate-contacts)
type Contact struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Company   string `json:"company"`
	Phone     string `json:"phone"`
}

func Handler(ctx context.Context, contacts [][]Contact) error {
	log.Printf("Received %d arrays of contacts for CSV generation.\n", len(contacts))

	processedBucketName := os.Getenv("PROCESSED_LEADS_BUCKET_NAME")
	if processedBucketName == "" {
		return fmt.Errorf("PROCESSED_LEADS_BUCKET_NAME environment variable not set")
	}

	// Flatten the 2D array of contacts into a single slice
	var allContacts []Contact
	for _, batchContacts := range contacts {
		allContacts = append(allContacts, batchContacts...)
	}

	log.Printf("Total unique contacts to write to CSV: %d\n", len(allContacts))

	// Create a buffer to write CSV data to
	b := &bytes.Buffer{}
	w := csv.NewWriter(b)

	// Write CSV header
	header := []string{"FirstName", "LastName", "Email", "Company", "Phone"}
	if err := w.Write(header); err != nil {
		return fmt.Errorf("failed to write CSV header: %w", err)
	}

	// Write contact data
	for _, contact := range allContacts {
		record := []string{
			contact.FirstName,
			contact.LastName,
			contact.Email,
			contact.Company,
			contact.Phone,
		}
		if err := w.Write(record); err != nil {
			return fmt.Errorf("failed to write CSV record: %w", err)
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return fmt.Errorf("failed to flush CSV writer: %w", err)
	}

	// Load AWS SDK config
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create S3 client
	s3Client := s3.NewFromConfig(cfg)

	// Generate a unique file name for the output CSV
	outputFileName := fmt.Sprintf("processed-leads-%s.csv", os.Getenv("AWS_REQUEST_ID")) // Using request ID for uniqueness

	// Upload the CSV to S3
	_, err = s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(processedBucketName),
		Key:    aws.String(outputFileName),
		Body:   bytes.NewReader(b.Bytes()),
		ContentType: aws.String("text/csv"),
	})
	if err != nil {
		return fmt.Errorf("failed to upload processed CSV to S3: %w", err)
	}

	log.Printf("Successfully uploaded processed CSV to s3://%s/%s\n", processedBucketName, outputFileName)

	return nil
}

func main() {
	lambda.Start(Handler)
}