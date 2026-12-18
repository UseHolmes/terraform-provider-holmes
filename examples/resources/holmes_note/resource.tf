# Every agent reads a pinned note.
resource "holmes_note" "off_limits" {
  product_id = holmes_product.shop.id
  title      = "Off limits"
  content    = "Never place a real order and never e-mail real customers."
  pinned     = true
}
