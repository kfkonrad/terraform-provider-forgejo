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

# Existing repository
data "forgejo_repository" "user" {
  owner = {
    login = "test_user"
  }
  name = "user_test_repo"
}

# Existing collaborator
data "forgejo_collaborator" "this" {
  repository = data.forgejo_repository.user.full_name
  user       = "test_collaborator"
}
