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

# Repository action variable
resource "forgejo_repository_action_variable" "this" {
  repository = forgejo_repository.personal.full_name
  name       = "my_variable"
  value      = "my_variable_value"
}
