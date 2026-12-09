package org.bhargavguntupalli.tradingsandboxapi.dto;

import com.fasterxml.jackson.annotation.JsonAlias;
import lombok.Getter;
import lombok.Setter;

@Getter @Setter
public class CompanyInfoDto {
    private String symbol;
    private String name;
    private String sector;
    private String industry;
    private String description;

    @JsonAlias("market_cap")
    private Double marketCap;

    @JsonAlias("pe_ratio")
    private Double peRatio;

    private Double eps;

    @JsonAlias("dividend_yield")
    private Double dividendYield;

    @JsonAlias("high_52w")
    private Double high52w;

    @JsonAlias("low_52w")
    private Double low52w;

    @JsonAlias("avg_volume")
    private Long avgVolume;

    private Double beta;
}
