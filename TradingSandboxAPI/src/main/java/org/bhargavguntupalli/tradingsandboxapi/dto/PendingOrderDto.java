package org.bhargavguntupalli.tradingsandboxapi.dto;

import lombok.Getter;
import lombok.Setter;

import java.math.BigDecimal;
import java.time.LocalDateTime;

@Getter @Setter
public class PendingOrderDto {
    private Long id;
    private String symbol;
    private String type;
    private BigDecimal quantity;
    private String status;
    private BigDecimal reservedAmount;
    private LocalDateTime createdAt;
    private LocalDateTime executedAt;
    private BigDecimal executedPrice;
    private String cancelReason;
}
