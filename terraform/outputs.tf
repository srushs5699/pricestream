output "ecr_repository_url" {
  description = "ECR repository URL for pushing the backend image"
  value       = aws_ecr_repository.app.repository_url
}

output "ecs_cluster_name" {
  description = "ECS cluster name"
  value       = aws_ecs_cluster.main.name
}

output "dynamodb_price_history_table" {
  value = aws_dynamodb_table.price_history.name
}

output "dynamodb_watchlist_table" {
  value = aws_dynamodb_table.watchlist.name
}

output "dynamodb_signals_table" {
  value = aws_dynamodb_table.signals.name
}

output "redis_endpoint" {
  value = "${aws_elasticache_cluster.redis.cache_nodes[0].address}:6379"
}
