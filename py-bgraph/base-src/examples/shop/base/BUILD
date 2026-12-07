# logging and config used everywhere
target log
  srcs log.py
target config
  srcs config.py
  deps :log
target testing
  srcs testing.py
  deps //base:log
  visibility public
