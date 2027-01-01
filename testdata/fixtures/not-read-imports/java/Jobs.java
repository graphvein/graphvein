package com.example;

import org.springframework.scheduling.annotation.Scheduled;

class Jobs {
  @Scheduled(cron = "0 0 * * * *")
  void run() {}
}
