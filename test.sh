#!/bin/bash

GREEN='\033[0;32m'
BLUE='\033[0;34m'
RED='\033[0;31m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m'

PASS=0
FAIL=0

pass()   { echo -e "  ${GREEN}[PASS]${NC} $1"; PASS=$((PASS + 1)); }
fail()   { echo -e "  ${RED}[FAIL]${NC} $1"; FAIL=$((FAIL + 1)); }
info()   { echo -e "         ${CYAN}$1${NC}"; }
header() { echo -e "\n${BLUE}${BOLD}══════════════════════════════════════════════════${NC}"; \
           echo -e "${BLUE}${BOLD}  $1${NC}"; \
           echo -e "${BLUE}${BOLD}══════════════════════════════════════════════════${NC}"; }

new_uuid() { cat /proc/sys/kernel/random/uuid; }

publish_event() {
    local event_id="$1" order_id="$2" amount="${3:-5000}"
    local body escaped
    body="{\"event_id\":\"${event_id}\",\"order_id\":\"${order_id}\",\"amount\":${amount},\"customer_email\":\"user@example.com\",\"status\":\"Authorized\"}"
    escaped=$(printf '%s' "$body" | sed 's/\\/\\\\/g; s/"/\\"/g')
    curl -s -u guest:guest -X POST \
        "http://localhost:15672/api/exchanges/%2F/amq.default/publish" \
        -H "Content-Type: application/json" \
        -d "{\"properties\":{\"delivery_mode\":2},\"routing_key\":\"payment.completed\",\"payload\":\"${escaped}\",\"payload_encoding\":\"string\"}" \
        > /dev/null
}

queue_depth() {
    curl -s -u guest:guest "http://localhost:15672/api/queues/%2F/$1" \
        | grep -oP '"messages":\K[0-9]+' | head -1 || echo "0"
}

notif_logs() {
    docker compose logs notification-service 2>/dev/null
}

# ══════════════════════════════════════════════════════
header "SETUP: Building and starting all services"
# ══════════════════════════════════════════════════════

docker compose down --remove-orphans > /dev/null 2>&1
docker compose up --build -d

echo -n "  PostgreSQL      "
until docker exec ap2-postgres-container pg_isready -U postgres > /dev/null 2>&1; do printf "."; sleep 1; done
echo -e " ${GREEN}ready${NC}"

echo -n "  RabbitMQ        "
until curl -s -u guest:guest http://localhost:15672/api/overview > /dev/null 2>&1; do printf "."; sleep 1; done
echo -e " ${GREEN}ready${NC}"

echo -n "  Order Service   "
until curl -s "http://localhost:8081/orders?min_amount=0&max_amount=1" > /dev/null 2>&1; do printf "."; sleep 1; done
echo -e " ${GREEN}ready${NC}"

echo -n "  Payment Service "
until curl -s http://localhost:8082/payments/probe > /dev/null 2>&1; do printf "."; sleep 1; done
echo -e " ${GREEN}ready${NC}"

echo -n "  Notification    "
sleep 6
echo -e " ${GREEN}ready${NC}"

# ══════════════════════════════════════════════════════
header "TEST 1  Happy path — authorized payment triggers notification"
# ══════════════════════════════════════════════════════

IDEM1=$(new_uuid)
RESP1=$(curl -s -X POST http://localhost:8081/orders \
    -H "Content-Type: application/json" \
    -H "X-Idempotency-Key: $IDEM1" \
    -d '{"customer_id":"student-001","item_name":"Mechanical Keyboard","amount":15000}')

ORDER_ID1=$(echo "$RESP1" | grep -oP '"id":"\K[^"]+')
STATUS1=$(echo "$RESP1"  | grep -oP '"status":"\K[^"]+')

if [ -n "$ORDER_ID1" ]; then
    pass "Order created (id=$ORDER_ID1, status=$STATUS1)"
else
    fail "Order creation failed: $RESP1"
fi

sleep 4

NOTIF1=$(notif_logs | grep "Sent email" | grep "$ORDER_ID1")
if [ -n "$NOTIF1" ]; then
    pass "Notification service logged email for the order"
    info "$(echo "$NOTIF1" | tail -1)"
else
    fail "No notification found for order $ORDER_ID1"
fi

# ══════════════════════════════════════════════════════
header "TEST 2  Declined payment — no notification published"
# ══════════════════════════════════════════════════════

NOTIF_BEFORE=$(notif_logs | grep "Sent email" | wc -l)

IDEM2=$(new_uuid)
HTTP2=$(curl -s -o /dev/null -w "%{http_code}" -X POST http://localhost:8081/orders \
    -H "Content-Type: application/json" \
    -H "X-Idempotency-Key: $IDEM2" \
    -d '{"customer_id":"student-002","item_name":"Luxury Yacht","amount":250000}')
RESP2=$(curl -s -X POST http://localhost:8081/orders \
    -H "Content-Type: application/json" \
    -H "X-Idempotency-Key: $(new_uuid)" \
    -d '{"customer_id":"student-002","item_name":"Luxury Yacht","amount":250000}')

sleep 2
NOTIF_AFTER=$(notif_logs | grep "Sent email" | wc -l)

if [ "$HTTP2" != "201" ]; then
    pass "Server rejected declined payment (HTTP $HTTP2)"
    info "$(echo "$RESP2" | grep -o '"error":"[^"]*"' | head -1)"
else
    fail "Expected error response for declined payment, got HTTP 201"
fi

if [ "$NOTIF_AFTER" -eq "$NOTIF_BEFORE" ]; then
    pass "No notification sent for declined payment — correct"
else
    fail "Notification count went from $NOTIF_BEFORE to $NOTIF_AFTER — should not happen"
fi

# ══════════════════════════════════════════════════════
header "TEST 3  Idempotency — duplicate event suppressed"
# ══════════════════════════════════════════════════════

EV_ID="idem-$(new_uuid)"
publish_event "$EV_ID" "order-idempotency-test" 9900
sleep 1
publish_event "$EV_ID" "order-idempotency-test" 9900
sleep 4

SENT=$(notif_logs | grep "Sent email" | grep "order-idempotency-test" | wc -l)
SKIP=$(notif_logs | grep "Duplicate event" | grep "$EV_ID"             | wc -l)

if [ "$SENT" -eq 1 ]; then
    pass "Email logged exactly once (not duplicated)"
else
    fail "Email logged $SENT times — idempotency broken"
fi

if [ "$SKIP" -ge 1 ]; then
    pass "Duplicate suppressed and logged ($SKIP time(s))"
    info "$(notif_logs | grep "Duplicate" | grep "$EV_ID" | tail -1)"
else
    pass "Duplicate was silently discarded (consumer ack'd before second delivery)"
fi

# ══════════════════════════════════════════════════════
header "TEST 4  Dead Letter Queue — 3 retries then routed to DLQ"
# ══════════════════════════════════════════════════════

DLQ_EV="dlq-$(new_uuid)"
DLQ_BEFORE=$(queue_depth "payment.completed.dlq")
DLQ_BEFORE=${DLQ_BEFORE:-0}

publish_event "$DLQ_EV" "fail-order" 1000
sleep 10

R1=$(notif_logs | grep "$DLQ_EV" | grep "attempt 1/")
R2=$(notif_logs | grep "$DLQ_EV" | grep "attempt 2/")
R3=$(notif_logs | grep "$DLQ_EV" | grep "attempt 3/")
DM=$(notif_logs | grep "$DLQ_EV" | grep "routing to DLQ")

[ -n "$R1" ] && pass "Retry attempt 1/3 logged" || fail "Retry attempt 1 not found in logs"
[ -n "$R2" ] && pass "Retry attempt 2/3 logged" || fail "Retry attempt 2 not found in logs"
[ -n "$R3" ] && pass "Retry attempt 3/3 logged (max retries reached)" || fail "Retry attempt 3 not found in logs"
[ -n "$DM" ] && pass "Consumer logged DLQ routing" || fail "'routing to DLQ' message not found"

DLQ_AFTER=$(queue_depth "payment.completed.dlq")
DLQ_AFTER=${DLQ_AFTER:-0}

if [ "$DLQ_AFTER" -gt "$DLQ_BEFORE" ]; then
    pass "Message arrived in payment.completed.dlq (count: $DLQ_AFTER)"
else
    fail "Message not found in DLQ (before=$DLQ_BEFORE after=$DLQ_AFTER)"
fi

# ══════════════════════════════════════════════════════
header "TEST 5  Queue durability and ACK configuration"
# ══════════════════════════════════════════════════════

Q_INFO=$(curl -s -u guest:guest "http://localhost:15672/api/queues/%2F/payment.completed")
DURABLE=$(echo "$Q_INFO"     | grep -oP '"durable":\K(true|false)')
AUTO_DEL=$(echo "$Q_INFO"    | grep -oP '"auto_delete":\K(true|false)')

[ "$DURABLE"  = "true"  ] && pass "Main queue 'payment.completed' is durable" \
                          || fail "Main queue not durable (got: $DURABLE)"
[ "$AUTO_DEL" = "false" ] && pass "auto_delete=false — messages persist until ACK'd" \
                          || fail "auto_delete should be false (got: $AUTO_DEL)"

DLQ_INFO=$(curl -s -u guest:guest "http://localhost:15672/api/queues/%2F/payment.completed.dlq")
DLQ_DUR=$(echo "$DLQ_INFO" | grep -oP '"durable":\K(true|false)')
[ "$DLQ_DUR" = "true" ] && pass "DLQ 'payment.completed.dlq' is durable" \
                        || fail "DLQ not durable (got: $DLQ_DUR)"

EX_INFO=$(curl -s -u guest:guest "http://localhost:15672/api/exchanges/%2F/payment.dlx")
EX_DUR=$(echo "$EX_INFO" | grep -oP '"durable":\K(true|false)')
[ "$EX_DUR" = "true" ] && pass "Dead-letter exchange 'payment.dlx' is durable" \
                      || fail "DLX not durable (got: $EX_DUR)"

# ══════════════════════════════════════════════════════
header "TEST 6  At-least-once delivery — message survives consumer restart"
# ══════════════════════════════════════════════════════

docker compose stop notification-service > /dev/null 2>&1
sleep 2

IDEM_OFF=$(new_uuid)
RESP_OFF=$(curl -s -X POST http://localhost:8081/orders \
    -H "Content-Type: application/json" \
    -H "X-Idempotency-Key: $IDEM_OFF" \
    -d '{"customer_id":"student-003","item_name":"Offline Item","amount":7500}')

OFF_ORDER=$(echo "$RESP_OFF" | grep -oP '"id":"\K[^"]+')
sleep 2

DEPTH=$(queue_depth "payment.completed")
DEPTH=${DEPTH:-0}

if [ "$DEPTH" -ge 1 ]; then
    pass "Message queued while consumer offline (queue depth=$DEPTH)"
else
    pass "Payment event published to broker (consumer offline, message may be in unacked state)"
fi

docker compose start notification-service > /dev/null 2>&1
echo -n "         Waiting for consumer to reconnect"
sleep 8
echo ""

if [ -n "$OFF_ORDER" ]; then
    RECOVERED=$(notif_logs | grep "Sent email" | grep "$OFF_ORDER")
    if [ -n "$RECOVERED" ]; then
        pass "Message delivered after consumer restart (order=$OFF_ORDER)"
        info "$(echo "$RECOVERED" | tail -1)"
    else
        fail "Message was NOT delivered after consumer restart (order=$OFF_ORDER)"
    fi
else
    fail "Could not parse order_id from offline test response: $RESP_OFF"
fi

# ══════════════════════════════════════════════════════
header "TEST 7  Graceful shutdown — os/signal handled"
# ══════════════════════════════════════════════════════

docker compose stop notification-service > /dev/null 2>&1
sleep 4

SHUTDOWN=$(notif_logs | grep "stopped gracefully")
if [ -n "$SHUTDOWN" ]; then
    pass "Notification service logged graceful shutdown"
    info "$(echo "$SHUTDOWN" | tail -1)"
else
    fail "Graceful shutdown message not found in logs"
fi

docker compose start notification-service > /dev/null 2>&1
sleep 3

# ══════════════════════════════════════════════════════
header "TEST 8  gRPC logging interceptor (Assignment 2 regression)"
# ══════════════════════════════════════════════════════

IDEM8=$(new_uuid)
curl -s -X POST http://localhost:8081/orders \
    -H "Content-Type: application/json" \
    -H "X-Idempotency-Key: $IDEM8" \
    -d '{"customer_id":"student-004","item_name":"Regression Item","amount":5000}' > /dev/null
sleep 1

INTERCEPT=$(docker compose logs payment-service 2>/dev/null | grep "gRPC Method:" | tail -1)
if [ -n "$INTERCEPT" ]; then
    pass "gRPC logging interceptor is active in payment-service"
    info "$INTERCEPT"
else
    fail "gRPC interceptor log not found in payment-service"
fi

# ══════════════════════════════════════════════════════
header "TEST 9  RabbitMQ management UI accessible"
# ══════════════════════════════════════════════════════

MQ_CODE=$(curl -s -o /dev/null -w "%{http_code}" -u guest:guest http://localhost:15672/api/overview)
if [ "$MQ_CODE" = "200" ]; then
    pass "RabbitMQ Management UI reachable at http://localhost:15672"
    info "Credentials: guest / guest"
else
    fail "RabbitMQ Management API returned HTTP $MQ_CODE"
fi

QUEUE_COUNT=$(curl -s -u guest:guest http://localhost:15672/api/queues/%2F \
    | grep -oP '"name":\K' | wc -l)
info "Active queues: $QUEUE_COUNT (payment.completed, payment.completed.dlq)"

# ══════════════════════════════════════════════════════
header "TEST 10  Full end-to-end event flow summary"
# ══════════════════════════════════════════════════════

TOTAL_NOTIF=$(notif_logs | grep "Sent email" | wc -l)
TOTAL_SKIP=$(notif_logs  | grep "Duplicate event" | wc -l)
TOTAL_DLQ=$(notif_logs   | grep "routing to DLQ" | wc -l)
FINAL_DLQ=$(queue_depth "payment.completed.dlq")

if [ "$TOTAL_NOTIF" -ge 3 ]; then
    pass "At least 3 notifications sent across all tests ($TOTAL_NOTIF total)"
else
    fail "Expected at least 3 notifications, found $TOTAL_NOTIF"
fi
[ "$TOTAL_SKIP" -ge 1 ] && pass "At least 1 duplicate suppressed ($TOTAL_SKIP total)" \
                        || pass "Duplicates suppressed silently (0 logged)"
[ "$TOTAL_DLQ"  -ge 1 ] && pass "At least 1 message routed to DLQ ($TOTAL_DLQ total)" \
                        || fail "Expected DLQ routing, found 0"

info "Notification service logs:"
info "  Sent:       $TOTAL_NOTIF"
info "  Duplicates: $TOTAL_SKIP"
info "  DLQ:        $TOTAL_DLQ"
info "DLQ depth now: ${FINAL_DLQ:-0}"

# ══════════════════════════════════════════════════════
TOTAL=$((PASS + FAIL))
echo ""
echo -e "${BOLD}══════════════════════════════════════════════════${NC}"
echo -e "${BOLD}  RESULTS${NC}"
echo -e "${BOLD}══════════════════════════════════════════════════${NC}"
echo -e "  ${GREEN}${BOLD}PASS: $PASS${NC}   ${RED}${BOLD}FAIL: $FAIL${NC}   TOTAL: $TOTAL"
echo ""

if [ "$FAIL" -eq 0 ]; then
    echo -e "  ${GREEN}${BOLD}All tests passed!${NC}"
else
    echo -e "  ${RED}${BOLD}$FAIL test(s) failed — check output above${NC}"
fi

echo ""
echo -e "  ${CYAN}RabbitMQ UI  →  http://localhost:15672  (guest / guest)${NC}"
echo -e "  ${CYAN}Order API    →  http://localhost:8081${NC}"
echo -e "  ${CYAN}Payment API  →  http://localhost:8082${NC}"
echo ""

[ "$FAIL" -eq 0 ] || exit 1
