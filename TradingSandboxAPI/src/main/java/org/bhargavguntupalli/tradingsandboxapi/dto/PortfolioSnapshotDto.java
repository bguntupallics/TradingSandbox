package org.bhargavguntupalli.tradingsandboxapi.dto;

import lombok.Getter;
import lombok.Setter;

import java.math.BigDecimal;
import java.time.LocalDate;

@Getter @Setter
public class PortfolioSnapshotDto {
    private LocalDate date;
    private BigDecimal totalValue;
    private BigDecimal cashBalance;
    private BigDecimal holdingsValue;
}
