# iam-audit-log — S3 lifecycle rules (RELEASE_CHECKLIST items 3 & 4)
#
# The bucket `iam-audit-archive` is provisioned by the platform Terraform
# workspace. Apply these rules in the same workspace or as a separate
# targeted apply against the bucket.
#
# RELEASE_CHECKLIST item 3: confirm no *default* Object Lock retention is set.
#   The archiver sets per-object COMPLIANCE retention explicitly on every
#   archive object (PutObjectRetention). A bucket-level default would also
#   lock every export object under exports/, which must expire after 7 days.
#   Verify: aws s3api get-object-lock-configuration --bucket iam-audit-archive
#   Expected: Mode absent (no default) or Mode = COMPLIANCE with Days = 0.
#
# WARNING: aws_s3_bucket_lifecycle_configuration REPLACES the bucket's WHOLE
# lifecycle configuration. Any rule added elsewhere (console, another
# workspace, a storage-class transition) is removed by this apply. Check first:
#   aws s3api get-bucket-lifecycle-configuration --bucket iam-audit-archive
# and move every existing rule into this resource (terraform import it if the
# platform workspace already manages one). Only one workspace may own it.
#
# RELEASE_CHECKLIST: exports/ and per-tier archive expiry (this file).
#   Export objects must expire after EXPORT_SIGNED_URL_TTL (default 7 days).
#   Without this rule, export objects accumulate and consume storage indefinitely.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

variable "audit_archive_bucket" {
  description = "Name of the iam-audit-archive S3 bucket"
  type        = string
  default     = "iam-audit-archive"
}

variable "export_expiration_days" {
  description = "Days until export objects expire (must be >= EXPORT_SIGNED_URL_TTL, default 7)"
  type        = number
  default     = 7
}

locals {
  # LLD §8.6 / §15.2: security and compliance rows expire in S3, per tier
  # prefix (access_90d is never archived). Days count from object creation,
  # which is at least AUDIT_HOT_WINDOW_DAYS after the newest row in the object,
  # while Object Lock retain-until counts from that row's occurred_at, so
  # expiry is always later than the retention. Never lower these.
  archive_tier_expiration_days = {
    "security_3y"   = 1096 # 3 years including a leap day
    "compliance_7y" = 2557 # 7 years including two leap days
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "audit_archive" {
  bucket = var.audit_archive_bucket

  # exports/ carry no Object Lock. The bucket is versioned, so expiry only adds
  # a delete marker: the noncurrent rule is what removes the data.
  rule {
    id     = "expire-export-objects"
    status = "Enabled"

    filter {
      prefix = "exports/"
    }

    expiration {
      days = var.export_expiration_days
    }

    noncurrent_version_expiration {
      noncurrent_days = 1
    }

    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }

  rule {
    id     = "remove-export-delete-markers"
    status = "Enabled"

    filter {
      prefix = "exports/"
    }

    expiration {
      expired_object_delete_marker = true
    }
  }

  # Archive objects. S3 never removes a version that is still under Object Lock,
  # whatever these rules say.
  dynamic "rule" {
    for_each = local.archive_tier_expiration_days
    content {
      id     = "expire-archive-${rule.key}"
      status = "Enabled"

      filter {
        prefix = "${rule.key}/"
      }

      expiration {
        days = rule.value
      }

      noncurrent_version_expiration {
        noncurrent_days = 30
      }

      abort_incomplete_multipart_upload {
        days_after_initiation = 7
      }
    }
  }

  dynamic "rule" {
    for_each = local.archive_tier_expiration_days
    content {
      id     = "remove-delete-markers-${rule.key}"
      status = "Enabled"

      filter {
        prefix = "${rule.key}/"
      }

      expiration {
        expired_object_delete_marker = true
      }
    }
  }
}
