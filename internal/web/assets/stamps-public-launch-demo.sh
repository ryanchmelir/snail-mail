#!/usr/bin/env bash
set -euo pipefail

export LC_ALL=C

esc=$'\033'
reset="${esc}[0m"
bold="${esc}[1m"
dim="${esc}[2m"

if [ "${STAMPS_DEMO_MODE:-dark}" = "light" ]; then
  red="${esc}[38;2;229;72;62m"
  muted="${esc}[38;2;85;95;90m"
  paper="${esc}[38;2;23;23;23m"
  line="${esc}[38;2;210;214;212m"
  ok="${esc}[38;2;35;122;64m"
else
  red="${esc}[38;2;229;72;62m"
  muted="${esc}[38;2;156;148;136m"
  paper="${esc}[38;2;247;242;232m"
  line="${esc}[38;2;75;70;64m"
  ok="${esc}[38;2;141;199;140m"
fi

delay=${STAMPS_DEMO_DELAY:-0.72}
short_delay=${STAMPS_DEMO_SHORT_DELAY:-0.38}
type_delay=${STAMPS_DEMO_TYPE_DELAY:-0.024}

cleanup() {
  printf "%b" "${reset}${esc}[?25h"
}
trap cleanup EXIT

clear_screen() {
  printf "%b" "${esc}[?25l${esc}[2J${esc}[H"
}

pause() {
  sleep "$delay"
}

short_pause() {
  sleep "$short_delay"
}

rule() {
  printf "%b\n" "${line}------------------------------------------------------------${reset}"
}

header() {
  printf "%b\n" "${muted}$ ssh stamps.sh${reset}"
  printf "%b%b%b  %bReal mail, sent like code.%b\n" "${bold}" "${paper}" "stamps.sh" "${muted}" "${reset}"
  rule
  printf "\n"
}

screen() {
  clear_screen
  header
}

kv() {
  printf "  %b%-11s%b %s\n" "${muted}" "$1" "${reset}" "$2"
}

home() {
  screen
  printf "%bwrite%b\n\n" "${red}" "${reset}"
  printf "  > write a letter\n"
  printf "    recipients\n"
  printf "    sender profile\n"
  printf "    help\n\n"
  printf "%bterminal -> paper -> mailbox%b\n" "${muted}" "${reset}"
  pause
}

write_entry() {
  screen
  printf "%bWrite%b\n\n" "${red}" "${reset}"
  kv "from" "${ok}sender profile ready${reset}"
  kv "to" "choose a recipient"
  kv "letter" "start writing"
  kv "preview" "not ready yet"
  printf "\n"
  printf "%bOne careful letter at a time.%b\n" "${muted}" "${reset}"
  pause
}

sender_ready() {
  screen
  printf "%bSender%b\n\n" "${red}" "${reset}"
  kv "profile" "Sample Sender"
  kv "address" "saved and checked"
  kv "email" "contact email saved"
  printf "\n"
  printf "%bReady to use as the return address.%b\n" "${muted}" "${reset}"
  pause
}

recipient_entry() {
  screen
  printf "%bRecipient%b\n\n" "${red}" "${reset}"
  kv "name" "Sample Recipient"
  kv "address" "demo mailing address"
  kv "status" "checking address..."
  printf "\n"
  printf "%bNo real address or customer data in this demo.%b\n" "${muted}" "${reset}"
  short_pause
}

address_check() {
  for step in "checking address." "checking address.." "checking address..."; do
    screen
    printf "%bRecipient%b\n\n" "${red}" "${reset}"
    kv "name" "Sample Recipient"
    kv "address" "demo mailing address"
    kv "status" "$step"
    printf "\n"
    printf "%bAsking the postal world whether this can be mailed.%b\n" "${muted}" "${reset}"
    short_pause
  done

  screen
  printf "%bRecipient%b\n\n" "${red}" "${reset}"
  kv "name" "Sample Recipient"
  kv "address" "demo mailing address"
  kv "status" "${ok}address checked${reset}"
  printf "\n"
  printf "%bReady to write.%b\n" "${muted}" "${reset}"
  pause
}

type_line() {
  local text=$1
  local i ch
  for ((i = 0; i < ${#text}; i++)); do
    ch=${text:i:1}
    printf "%s" "$ch"
    sleep "$type_delay"
  done
  printf "\n"
  sleep 0.12
}

letter_editor() {
  screen
  printf "%bLetter%b\n\n" "${red}" "${reset}"
  printf "%b" "${paper}"
  type_line "Hi there,"
  type_line ""
  type_line "This came from my terminal."
  type_line "Hope it makes your day."
  type_line ""
  type_line "- stamps.sh"
  printf "%b\n" "${reset}"
  pause
}

review() {
  screen
  printf "%bReview%b\n\n" "${red}" "${reset}"
  kv "to" "Sample Recipient"
  kv "from" "Sample Sender"
  kv "address" "${ok}checked${reset}"
  kv "pages" "1"
  kv "price" "\$2.99"
  kv "preview" "${ok}ready${reset}"
  printf "\n"
  printf "  [ preview ]   [ pay ]\n\n"
  printf "%bPreview the page, then pay in the browser.%b\n" "${muted}" "${reset}"
  sleep 1.05
}

payment_handoff() {
  screen
  printf "%bPayment handoff%b\n\n" "${red}" "${reset}"
  printf "  Opening browser...\n\n"
  short_pause
  printf "%bStripe Checkout%b\n" "${bold}" "${reset}"
  rule
  kv "item" "stamps.sh letter"
  kv "total" "\$2.99"
  kv "preview" "Letter Preview: open preview"
  kv "card" "entered with Stripe"
  printf "\n"
  printf "%bReturn to the terminal after payment.%b\n" "${muted}" "${reset}"
  sleep 1.15
}

done_screen() {
  screen
  printf "%bterminal -> paper -> mailbox%b\n\n" "${red}" "${reset}"
  printf "  Write in SSH.\n"
  printf "  Preview the page.\n"
  printf "  Pay in the browser.\n"
  printf "  Real mail gets sent.\n\n"
  printf "%bssh stamps.sh%b\n" "${muted}" "${reset}"
  sleep 1.35
}

home
write_entry
sender_ready
recipient_entry
address_check
letter_editor
review
payment_handoff
done_screen
