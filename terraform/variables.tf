variable "aws_region" {
  description = "AWS region"
  type        = string
  default     = "us-east-1"
}

variable "app_name" {
  description = "Application name prefix for all resources"
  type        = string
  default     = "pricestream"
}

variable "environment" {
  description = "Deployment environment"
  type        = string
  default     = "prod"
}

variable "vpc_id" {
  description = "VPC ID for ECS tasks and Redis"
  type        = string
}

variable "subnet_ids" {
  description = "List of subnet IDs for ECS and ElastiCache"
  type        = list(string)
}
