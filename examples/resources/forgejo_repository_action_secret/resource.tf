terraform {
  required_providers {
    forgejo = {
      source = "kfkonrad/forgejo"
    }
  }
}

provider "forgejo" {
  host = "http://localhost:3000"
}

# Personal repository
resource "forgejo_repository" "personal" {
  name = "personal_test_repo"
}

# Repository action secret
resource "forgejo_repository_action_secret" "this" {
  repository = forgejo_repository.personal.full_name
  name       = "my_secret"
  data       = "my_secret_value"
}
