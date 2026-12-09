package org.bhargavguntupalli.tradingsandboxapi.dto;

import lombok.Getter;
import lombok.Setter;

import java.math.BigDecimal;
import java.time.LocalDateTime;

@Getter @Setter
public class WatchlistItemDto {
    private Long id;
    private String symbol;
    private LocalDateTime addedAt;
    private BigDecimal currentPrice;
}
