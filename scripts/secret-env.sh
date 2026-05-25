#!/bin/sh

resolve_file_secret() {
  var_name="$1"
  file_var_name="${var_name}_FILE"

  eval "direct_value=\${$var_name:-}"
  eval "file_value=\${$file_var_name:-}"

  if [ -n "$direct_value" ] && [ -n "$file_value" ]; then
    echo "ERROR: both $var_name and $file_var_name are set; use only one" >&2
    exit 1
  fi

  if [ -n "$file_value" ]; then
    if [ ! -r "$file_value" ]; then
      echo "ERROR: $file_var_name points to unreadable file: $file_value" >&2
      exit 1
    fi

    secret_value="$(tr -d '\r\n' < "$file_value")"

    if [ -z "$secret_value" ]; then
      echo "ERROR: $file_var_name points to an empty secret file: $file_value" >&2
      exit 1
    fi

    export "$var_name=$secret_value"
    unset "$file_var_name"

    echo "Resolved $var_name from $file_var_name"
  fi
}
