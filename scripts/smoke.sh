#!/usr/bin/env bash
# Buys something through the gateway, with PAYMENT_SIMULATION=true.
# Usage: ADMIN_EMAIL=... ADMIN_PASSWORD=... scripts/smoke.sh [http://localhost:8080]
set -euo pipefail

base="${1:-http://localhost:8080}/api/v1"
: "${ADMIN_EMAIL:?}" "${ADMIN_PASSWORD:?}"
run="$(date +%s)$RANDOM"

# call <expected status> <method> <path> <token> [json]; prints the body
call() {
  local want=$1 method=$2 path=$3 token=$4 body=${5:-} out status
  out=$(curl -sS -w '\n%{http_code}' -X "$method" "$base$path" \
    -H 'Content-Type: application/json' ${token:+-H "Authorization: Bearer $token"} ${body:+-d "$body"})
  status=${out##*$'\n'}
  if [ "$status" != "$want" ]; then
    echo "FAIL $method $path: $status, expected $want: ${out%$'\n'*}" >&2
    exit 1
  fi
  echo "ok   $method $path $status" >&2
  echo "${out%$'\n'*}"
}
expect() { [ "$2" = "$3" ] || { echo "FAIL $1: $2, expected $3" >&2; exit 1; }; echo "ok   $1 = $2" >&2; }

admin=$(call 201 POST /auth/login "" "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$ADMIN_PASSWORD\"}" | jq -r .accessToken)
user=$(call 201 POST /auth/register "" "{\"email\":\"ana$run@example.com\",\"password\":\"long enough\",\"firstName\":\"Ana\",\"lastName\":\"Li\"}" | jq -r .accessToken)
other=$(call 201 POST /auth/register "" "{\"email\":\"bob$run@example.com\",\"password\":\"long enough\",\"firstName\":\"Bob\",\"lastName\":\"Ma\"}" | jq -r .accessToken)

product="{\"name\":\"Lamp $run\",\"price\":12.5,\"stock\":5,\"sku\":\"L-$run\"}"
call 401 POST /products "" "$product" > /dev/null
call 403 POST /products "$user" "$product" > /dev/null
id=$(call 201 POST /products "$admin" "$product" | jq -r .id)
expect "search result" "$(call 200 GET "/products/search?q=$run" "" | jq -r .total)" 1

order() { # <quantity> [payment method]
  echo "{\"items\":[{\"product_id\":\"$id\",\"quantity\":$1,\"unit_price\":0.01}],\"customer_name\":\"Ana\",\"payment_method_id\":\"${2:-pm_card_visa}\",
    \"shipping_address\":{\"street\":\"1 Main St\",\"city\":\"Bangkok\",\"zip_code\":\"10110\",\"country\":\"TH\"}}"
}
stock() { call 200 GET "/products/$id" "" | jq -r .stock; }

call 401 POST /orders "" "$(order 1)" > /dev/null
call 400 POST /orders "$user" "$(order -1)" > /dev/null
call 409 POST /orders "$user" "$(order 6)" > /dev/null
call 409 POST /orders "$user" "$(order 2 pm_card_declined)" > /dev/null
expect "stock after a declined card" "$(stock)" 5

created=$(call 201 POST /orders "$user" "$(order 2)")
oid=$(jq -r .id <<< "$created")
expect "order status" "$(jq -r .status <<< "$created")" confirmed
expect "price comes from the catalogue" "$(jq -r .total_amount <<< "$created")" 32.99
expect "stock after the order" "$(stock)" 3
call 200 GET "/orders/$oid" "$user" > /dev/null
call 404 GET "/orders/$oid" "$other" > /dev/null
expect "payment" "$(call 200 GET "/payments/order/$oid" "$user" | jq -r '"\(.amount) \(.status)"')" "3299 succeeded"
call 404 GET "/payments/order/$oid" "$other" > /dev/null

call 200 POST "/orders/$oid/cancel" "$user" > /dev/null
expect "stock after cancelling" "$(stock)" 5
expect "payment after cancelling" "$(call 200 GET "/payments/order/$oid" "$user" | jq -r .status)" refunded
echo "All good."
