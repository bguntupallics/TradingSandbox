package org.bhargavguntupalli.tradingsandboxapi.security;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.security.core.AuthenticationException;
import org.springframework.security.web.authentication.SimpleUrlAuthenticationFailureHandler;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;

@Component
public class OAuth2AuthenticationFailureHandler extends SimpleUrlAuthenticationFailureHandler {

    private final HttpCookieOAuth2AuthorizationRequestRepository authorizationRequestRepository;
    private final String frontendUrl;

    public OAuth2AuthenticationFailureHandler(
            HttpCookieOAuth2AuthorizationRequestRepository authorizationRequestRepository,
            @Value("${app.frontend-url}") String frontendUrl) {
        this.authorizationRequestRepository = authorizationRequestRepository;
        this.frontendUrl = frontendUrl;
    }

    @Override
    public void onAuthenticationFailure(HttpServletRequest request,
                                         HttpServletResponse response,
                                         AuthenticationException exception) throws IOException {
        String mode = authorizationRequestRepository.getMode(request);
        authorizationRequestRepository.removeAuthorizationRequestCookies(response);

        String errorMessage = exception.getLocalizedMessage() != null
                ? exception.getLocalizedMessage()
                : "Authentication failed";

        String page = "register".equals(mode) ? "/register" : "/login";
        String redirectUrl = frontendUrl + page + "?error=" +
                URLEncoder.encode(errorMessage, StandardCharsets.UTF_8);

        getRedirectStrategy().sendRedirect(request, response, redirectUrl);
    }
}
