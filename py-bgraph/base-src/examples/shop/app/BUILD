target server
  kind bin
  srcs main.py routes.py
  deps //lib/http //lib/money :cart
target cart
  srcs cart.py
  deps //lib/money:money
target cart_test
  kind test
  srcs cart_test.py
  deps :cart //base:testing
