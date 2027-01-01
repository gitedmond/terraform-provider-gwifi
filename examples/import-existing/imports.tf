# Adopt an existing Google Wifi / Nest Wifi network into Terraform / OpenTofu state
# using native import blocks (Terraform >= 1.5 / OpenTofu >= 1.7):
#
#   tofu plan -generate-config-out=generated.tf
#
# Replace <GROUP_ID>, <STRUCTURE_ID>, and <STATION_ID> with values from `data.gwifi_group` / `data.gwifi_stations`.

terraform {
  required_providers {
    gwifi = {
      source  = "gitedmond/gwifi"
      version = "~> 0.1"
    }
  }
}

provider "gwifi" {}

import {
  to = gwifi_dns.main
  id = "<GROUP_ID>"
}

import {
  to = gwifi_network_features.home
  id = "<GROUP_ID>"
}

import {
  to = gwifi_lan.home
  id = "<GROUP_ID>"
}

import {
  to = gwifi_privacy.home
  id = "<GROUP_ID>"
}

import {
  to = gwifi_preferences.home
  id = "<STRUCTURE_ID>"
}

import {
  to = gwifi_static_ip.server
  id = "<GROUP_ID>/<STATION_ID>"
}
