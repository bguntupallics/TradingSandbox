package org.bhargavguntupalli.tradingsandboxapi;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.scheduling.annotation.EnableScheduling;

@SpringBootApplication
@EnableScheduling
public class TradingSandboxApiApplication {

    public static void main(String[] args) {
        SpringApplication.run(TradingSandboxApiApplication.class, args);
    }

}
