#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Check the binding and overall statement coverage from a Go coverage profile.
set -euo pipefail

main() {
  if [[ "${#}" -ne 1 ]]; then
    echo "Usage: ${0##*/} <go-coverage-profile>" >&2
    exit 2
  fi

  local profile="${1}"

  # Go profiles give each block a statement count and an execution count.
  awk '
    NR == 1 && /^mode: (set|count|atomic)$/ { next }
    NR == 1 || NF != 3 || $1 !~ /:/ || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ {
      printf "%s:%d: invalid Go coverage profile\n", FILENAME, FNR > "/dev/stderr"
      invalid = 1
      exit 1
    }
    {
      total += $2
      if ($3 > 0) covered += $2
    }
    # The binding floor covers production Go statements only.
    $1 !~ /_test\.go:/ && /^github\.com\/NVIDIA\/go-dcgm\/pkg\/dcgm\/[^/:]+:/ {
      binding_total += $2
      if ($3 > 0) binding_covered += $2
    }
    END {
      if (invalid) exit 1
      if (binding_total == 0 || total == 0) {
        print "coverage report must contain binding and overall statements" > "/dev/stderr"
        exit 1
      }
      printf "pkg/dcgm Go statements: %d/%d (%.2f%%)\n",
        binding_covered, binding_total, 100 * binding_covered / binding_total
      printf "Published Go statements: %d/%d (%.2f%%)\n",
        covered, total, 100 * covered / total
      if (10 * binding_covered < 9 * binding_total || 10 * covered < 9 * total) {
        print "pkg/dcgm and published Go statement coverage must each reach 90%" > "/dev/stderr"
        exit 1
      }
    }
  ' "${profile}"
}

main "${@}"
