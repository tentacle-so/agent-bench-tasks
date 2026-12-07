target money
  srcs money.py round.py
  deps //base:log fx
  tags core
target fx
  srcs fx.py
  deps //base:config
  visibility private
target money_test
  kind test
  srcs money_test.py
  deps :money //base:testing
