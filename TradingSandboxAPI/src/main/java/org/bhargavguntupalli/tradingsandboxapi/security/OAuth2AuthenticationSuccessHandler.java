package org.bhargavguntupalli.tradingsandboxapi.security;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.bhargavguntupalli.tradingsandboxapi.models.*;
import org.bhargavguntupalli.tradingsandboxapi.repositories.RoleRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.bhargavguntupalli.tradingsandboxapi.services.NotificationService;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.oauth2.core.oidc.user.OidcUser;
import org.springframework.security.web.authentication.SimpleUrlAuthenticationSuccessHandler;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.math.BigDecimal;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Optional;

@Component
public class OAuth2AuthenticationSuccessHandler extends SimpleUrlAuthenticationSuccessHandler {

    private final UserRepository userRepository;
    private final RoleRepository roleRepository;
    private final JwtProvider jwtProvider;
    private final CookieUtil cookieUtil;
    private final HttpCookieOAuth2AuthorizationRequestRepository authorizationRequestRepository;
    private final NotificationService notificationService;
    private final String frontendUrl;

    public OAuth2AuthenticationSuccessHandler(UserRepository userRepository,
                                              RoleRepository roleRepository,
                                              JwtProvider jwtProvider,
                                              CookieUtil cookieUtil,
                                              HttpCookieOAuth2AuthorizationRequestRepository authorizationRequestRepository,
                                              NotificationService notificationService,
                                              @Value("${app.frontend-url}") String frontendUrl) {
        this.userRepository = userRepository;
        this.roleRepository = roleRepository;
        this.jwtProvider = jwtProvider;
        this.cookieUtil = cookieUtil;
        this.authorizationRequestRepository = authorizationRequestRepository;
        this.notificationService = notificationService;
        this.frontendUrl = frontendUrl;
    }

    @Override
    public void onAuthenticationSuccess(HttpServletRequest request,
                                         HttpServletResponse response,
                                         Authentication authentication) throws IOException {
        OidcUser oidcUser = (OidcUser) authentication.getPrincipal();

        String googleId = oidcUser.getSubject();
        String email = oidcUser.getEmail();
        String firstName = oidcUser.getGivenName() != null ? oidcUser.getGivenName() : "";
        String lastName = oidcUser.getFamilyName() != null ? oidcUser.getFamilyName() : "";

        String mode = authorizationRequestRepository.getMode(request);
        boolean isLoginMode = "login".equals(mode);

        User user = processOAuth2User(googleId, email, firstName, lastName, isLoginMode);

        // Clean up OAuth2 authorization request cookies
        authorizationRequestRepository.removeAuthorizationRequestCookies(response);

        if (user == null) {
            // Login mode and no account found — redirect to register with message
            String error = URLEncoder.encode(
                    "No account found with this Google email. Please sign up first.",
                    StandardCharsets.UTF_8);
            getRedirectStrategy().sendRedirect(request, response,
                    frontendUrl + "/register?error=" + error);
            return;
        }

        // Build an Authentication with the user's username and role for JWT generation
        Authentication jwtAuth = new UsernamePasswordAuthenticationToken(
                user.getUsername(),
                null,
                List.of(new SimpleGrantedAuthority(user.getRole().getName().name()))
        );

        String token = jwtProvider.generateToken(jwtAuth);
        cookieUtil.addJwtCookie(response, token);

        String redirectPath = user.isProfileComplete() ? "/dashboard" : "/complete-profile";
        getRedirectStrategy().sendRedirect(request, response, frontendUrl + redirectPath);
    }

    /**
     * @return the User to log in, or null if login mode and no account exists
     */
    private User processOAuth2User(String googleId, String email,
                                    String firstName, String lastName,
                                    boolean loginOnly) {
        // 1. Find by Google ID — returning user
        Optional<User> byGoogleId = userRepository.findByGoogleId(googleId);
        if (byGoogleId.isPresent()) {
            return byGoogleId.get();
        }

        // 2. Find by email — existing email/password user, link Google ID
        Optional<User> byEmail = userRepository.findByEmail(email);
        if (byEmail.isPresent()) {
            User existing = byEmail.get();
            existing.setGoogleId(googleId);
            return userRepository.save(existing);
        }

        // 3. No existing account
        if (loginOnly) {
            return null; // signal to redirect to register
        }

        // 4. Register mode — create new user
        RoleEntity defaultRole = roleRepository.findByName(Role.ROLE_USER)
                .orElseThrow(() -> new IllegalStateException("ROLE_USER not found"));

        String baseUsername = email.substring(0, email.indexOf('@'));
        String username = ensureUniqueUsername(baseUsername);

        User newUser = new User();
        newUser.setUsername(username);
        newUser.setPassword(null);
        newUser.setEmail(email);
        newUser.setFirstName(firstName);
        newUser.setLastName(lastName);
        newUser.setGoogleId(googleId);
        newUser.setAuthProvider(AuthProvider.GOOGLE);
        newUser.setEmailVerified(true);
        newUser.setProfileComplete(false);
        newUser.setThemePreference(Theme.LIGHT);
        newUser.setCashBalance(BigDecimal.valueOf(100_000.00));
        newUser.setRole(defaultRole);

        User saved = userRepository.save(newUser);

        notificationService.createNotification(saved, NotificationType.WELCOME,
                "Welcome to TradingSandbox!",
                "You've been given $100,000 in virtual cash to start trading. Search for stocks and start building your portfolio!",
                null, null);

        return saved;
    }

    private String ensureUniqueUsername(String base) {
        String candidate = base;
        int suffix = 1;
        while (userRepository.findByUsername(candidate).isPresent()) {
            candidate = base + suffix++;
        }
        return candidate;
    }
}
