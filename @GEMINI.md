# Product Description

This document outlines the design and implementation plan for an automated data pipeline designed to process lead business contacts. The system ingests raw Comma-Separated Values (CSV) files containing contact information in arbitrary formats, standardizes the data into a unified structure using AI, removes duplicate entries, and outputs a clean, consolidated CSV file ready for use.

The pipeline is built on a serverless architecture using AWS services, ensuring scalability, resilience, and cost-efficiency. It is triggered via an API call, orchestrated by AWS Step Functions, and leverages AWS Lambda functions written in Golang for all data processing tasks. The entire infrastructure is defined and managed using the Serverless Framework to streamline development, deployment, and lifecycle management.

***

# System Architecture

The pipeline follows an event-driven, orchestrated workflow pattern.

1.  **Initiation**: A user uploads a raw CSV file to a designated S3 bucket (`raw-leads-bucket`).
2.  **Trigger**: The user or an automated system makes a `POST` request to an AWS API Gateway endpoint, providing the `bucket` and `key` of the uploaded file.
3.  **Orchestration**: API Gateway triggers an AWS Step Functions State Machine execution, passing the file location as input.
4.  **Batching**: A preliminary Lambda function (`prepare-batches`) is invoked. It reads the CSV file from S3 and splits the workload into a series of batches or chunks (e.g., an array of objects, each defining a range of rows). This allows for parallel processing of large files.
5.  **Parallel Processing (Step Functions `Map` State)**: The Step Functions `Map` state iterates over the array of batches. Each batch is processed concurrently in its own isolated branch, which consists of the following steps:
    *   **Standardization**: A Go Lambda (`standardize-contacts`) reads its assigned rows from the source CSV. For each row, it invokes the OpenAI API to interpret the unstructured data and transform it into a predefined JSON format (e.g., `{ "firstName": "...", "lastName": "...", "email": "...", "company": "..." }`).
    *   **Deduplication**: The standardized list of contacts is passed to a second Go Lambda (`deduplicate-contacts`). This function checks for the existence of each contact against a central data store (e.g., a DynamoDB table, using the email address as a primary key) to filter out duplicates.
6.  **Aggregation**: Once all parallel branches are complete, the Step Functions workflow aggregates the cleaned, deduplicated lists of contacts from each branch into a single, unified array.
7.  **Finalization**:
    *   A final Go Lambda (`generate-csv`) takes the aggregated array of contacts.
    *   It converts the JSON data into a CSV format string.
    *   It uploads the final CSV file to a separate S3 bucket (`processed-leads-bucket`).
8.  **Completion**: The Step Functions workflow successfully completes.

***

# Core Requirements

## Functional Requirements
- **F1**: The system must provide an API endpoint to trigger the processing workflow.
- **F2**: The pipeline must be able to read CSV files from an S3 bucket.
- **F3**: The system must handle CSV files with arbitrary column structures and orderings.
- **F4**: Data standardization must be performed by an external AI service (OpenAI).
- **F5**: The output data must conform to a predefined, consistent JSON schema before final CSV conversion.
- **F6**: The system must perform deduplication against previously processed contacts.
- **F7**: The pipeline must support parallel processing to handle large files efficiently.
- **F8**: The final output must be a single, aggregated CSV file stored in a designated S3 bucket.

## Non-Functional Requirements
- **NF1**: **Scalability**: The architecture must scale automatically to handle large input files and high request volumes.
- **NF2**: **Manageability**: The entire infrastructure must be defined as code and deployable via the Serverless Framework.
- **NF3**: **Language**: All AWS Lambda functions must be implemented in Golang.
- **NF4**: **Security**: Access between services (API Gateway, Lambda, S3, Step Functions) must be secured using IAM roles. The API endpoint should be protected (e.g., with an API Key).
- **NF5**: **Cost-Effectiveness**: The solution must leverage serverless components to minimize idle costs.

## Technology Stack
- **Orchestration**: AWS Step Functions
- **Compute**: AWS Lambda (Golang)
- **API**: AWS API Gateway
- **Storage**: AWS S3, AWS DynamoDB (for deduplication)
- **AI Service**: OpenAI API
- **Deployment**: Serverless Framework

***

# Implementation Tasks

1.  **Project Setup & Configuration**
    - [ ] Initialize a new project using `serverless create --template aws-go-mod`.
    - [ ] Configure `serverless.yml` with basic provider information (region, stage, etc.).
    - [ ] Add the `serverless-step-functions` plugin to `serverless.yml`.
    - [ ] Define environment variables for the OpenAI API Key using a secure method (e.g., AWS Secrets Manager or Parameter Store).

2.  **IAM & S3 Resources**
    - [ ] Define two S3 buckets in the `resources` section of `serverless.yml`: one for raw uploads and one for processed files.
    - [ ] Define a DynamoDB table resource for deduplication, specifying a primary key (e.g., `email`).
    - [ ] Define the master IAM role for the Step Functions State Machine.
    - [ ] Define specific IAM execution roles for each Lambda function, granting the minimum required permissions (e.g., S3 read for processing Lambdas, S3 write for the final Lambda, DynamoDB read/write for the deduplication Lambda).

3.  **Step Functions State Machine Definition**
    - [ ] In `serverless.yml`, define the Step Functions state machine (`LeadsPipeline`).
    - [ ] Define the `prepare-batches` state.
    - [ ] Define the `Map` state for parallel processing.
    - [ ] Define the `standardize-contacts` and `deduplicate-contacts` states within the `Map` iterator.
    - [ ] Define the `generate-csv` state after the Map state.
    - [ ] Configure input/output paths (`ResultPath`, `OutputPath`) for each state to correctly pass data through the workflow.

4.  **Lambda Function Development (Golang)**
    - [ ] **`prepare-batches`**:
        - Create a Go function that accepts a file location.
        - Implement logic to read the CSV from S3 (using `aws-sdk-go-v2`).
        - Determine batching strategy (e.g., 100 rows per batch).
        - Return a JSON array of batch definitions.
    - [ ] **`standardize-contacts`**:
        - Create a Go function that accepts a batch definition.
        - Read the specified rows from the S3 object.
        - For each row, construct a prompt and call the OpenAI API (using an OpenAI Go client library).
        - Parse the AI response and map it to the standard Go struct.
        - Return an array of standardized contact structs.
    - [ ] **`deduplicate-contacts`**:
        - Create a Go function that accepts an array of standardized contacts.
        - For each contact, query the DynamoDB table to see if the key (email) exists.
        - Return a filtered array containing only new contacts.
        - Implement logic to write the new, unique contacts to the DynamoDB table.
    - [ ] **`generate-csv`**:
        - Create a Go function that accepts the aggregated array of all unique contacts.
        - Use Go's `encoding/csv` package to convert the array of structs into a CSV string.
        - Upload the resulting file to the `processed-leads-bucket` in S3.

5.  **API Gateway Endpoint**
    - [ ] In `serverless.yml`, define an HTTP event for the `LeadsPipeline` Step Function.
    - [ ] Configure the event as a `POST` request on a path like `/process-csv`.
    - [ ] Enable API Key protection for the endpoint.

6.  **Deployment and Testing**
    - [ ] Deploy the stack using `serverless deploy`.
    - [ ] Manually upload a sample CSV to the raw bucket.
    - [ ] Use a tool like `curl` or Postman to call the deployed API Gateway endpoint with the S3 bucket and key.
    - [ ] Verify the Step Functions execution in the AWS Console.
    - [ ] Check for the final, processed CSV in the processed bucket.

7.  **Documentation**
    - [ ] Create a `README.md` file explaining how to set up, deploy, and use the pipeline.
