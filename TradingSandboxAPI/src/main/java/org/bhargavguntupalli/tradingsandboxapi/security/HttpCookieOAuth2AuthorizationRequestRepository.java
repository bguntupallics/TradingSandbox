package org.bhargavguntupalli.tradingsandboxapi.security;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.http.Cookie;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.security.oauth2.client.web.AuthorizationRequestRepository;
import org.springframework.security.oauth2.core.endpoint.OAuth2AuthorizationRequest;
import org.springframework.stereotype.Component;

import java.util.Base64;
import java.util.HashMap;
import java.util.Map;
import java.util.Set;

@Component
public class HttpCookieOAuth2AuthorizationRequestRepository
        implements AuthorizationRequestRepository<OAuth2AuthorizationRequest> {

    private static final Logger logger = LoggerFactory.getLogger(HttpCookieOAuth2AuthorizationRequestRepository.class);

    private static final String COOKIE_NAME = "oauth2_auth_request";
    private static final String MODE_COOKIE_NAME = "oauth2_auth_mode";
    private static final int COOKIE_EXPIRE_SECONDS = 180; // 3 minutes

    private static final ObjectMapper objectMapper = new ObjectMapper();

    @Override
    public OAuth2AuthorizationRequest loadAuthorizationRequest(HttpServletRequest request) {
        return getCookie(request, COOKIE_NAME);
    }

    @Override
    public void saveAuthorizationRequest(OAuth2AuthorizationRequest authorizationRequest,
                                         HttpServletRequest request,
                                         HttpServletResponse response) {
        if (authorizationRequest == null) {
            deleteCookie(response, COOKIE_NAME);
            deleteCookie(response, MODE_COOKIE_NAME);
            return;
        }
        String serialized = serialize(authorizationRequest);
        Cookie cookie = new Cookie(COOKIE_NAME, serialized);
        cookie.setPath("/");
        cookie.setHttpOnly(true);
        cookie.setMaxAge(COOKIE_EXPIRE_SECONDS);
        response.addCookie(cookie);

        // Persist the mode (login vs register) from the query parameter
        String mode = request.getParameter("mode");
        if (mode != null) {
            Cookie modeCookie = new Cookie(MODE_COOKIE_NAME, mode);
            modeCookie.setPath("/");
            modeCookie.setHttpOnly(true);
            modeCookie.setMaxAge(COOKIE_EXPIRE_SECONDS);
            response.addCookie(modeCookie);
        }
    }

    @Override
    public OAuth2AuthorizationRequest removeAuthorizationRequest(HttpServletRequest request,
                                                                  HttpServletResponse response) {
        OAuth2AuthorizationRequest authRequest = loadAuthorizationRequest(request);
        if (authRequest != null) {
            deleteCookie(response, COOKIE_NAME);
        }
        return authRequest;
    }

    public void removeAuthorizationRequestCookies(HttpServletResponse response) {
        deleteCookie(response, COOKIE_NAME);
        deleteCookie(response, MODE_COOKIE_NAME);
    }

    public String getMode(HttpServletRequest request) {
        if (request.getCookies() == null) return null;
        for (Cookie cookie : request.getCookies()) {
            if (MODE_COOKIE_NAME.equals(cookie.getName())) {
                return cookie.getValue();
            }
        }
        return null;
    }

    private void deleteCookie(HttpServletResponse response, String name) {
        Cookie cookie = new Cookie(name, "");
        cookie.setPath("/");
        cookie.setHttpOnly(true);
        cookie.setMaxAge(0);
        response.addCookie(cookie);
    }

    private OAuth2AuthorizationRequest getCookie(HttpServletRequest request, String name) {
        if (request.getCookies() == null) return null;
        for (Cookie cookie : request.getCookies()) {
            if (name.equals(cookie.getName())) {
                return deserialize(cookie.getValue());
            }
        }
        return null;
    }

    /**
     * Serializes the OAuth2AuthorizationRequest to a JSON string encoded in Base64.
     * Only the essential fields are stored, avoiding Java's ObjectInputStream deserialization
     * which is vulnerable to arbitrary code execution attacks.
     */
    private String serialize(OAuth2AuthorizationRequest request) {
        try {
            Map<String, Object> data = new HashMap<>();
            data.put("authorizationUri", request.getAuthorizationUri());
            data.put("clientId", request.getClientId());
            data.put("redirectUri", request.getRedirectUri());
            data.put("scopes", request.getScopes());
            data.put("state", request.getState());
            data.put("authorizationRequestUri", request.getAuthorizationRequestUri());
            data.put("grantType", request.getGrantType().getValue());
            if (request.getAdditionalParameters() != null && !request.getAdditionalParameters().isEmpty()) {
                data.put("additionalParameters", request.getAdditionalParameters());
            }
            if (request.getAttributes() != null && !request.getAttributes().isEmpty()) {
                data.put("attributes", request.getAttributes());
            }
            String json = objectMapper.writeValueAsString(data);
            return Base64.getUrlEncoder().withoutPadding().encodeToString(json.getBytes(java.nio.charset.StandardCharsets.UTF_8));
        } catch (JsonProcessingException e) {
            throw new IllegalStateException("Failed to serialize OAuth2 authorization request", e);
        }
    }

    /**
     * Deserializes the OAuth2AuthorizationRequest from a Base64-encoded JSON string.
     * This is safe because it only reads known JSON fields and reconstructs the request
     * using the builder pattern -- no arbitrary class instantiation is possible.
     */
    @SuppressWarnings("unchecked")
    private OAuth2AuthorizationRequest deserialize(String value) {
        try {
            byte[] bytes = Base64.getUrlDecoder().decode(value);
            String json = new String(bytes, java.nio.charset.StandardCharsets.UTF_8);
            Map<String, Object> data = objectMapper.readValue(json, new TypeReference<>() {});

            OAuth2AuthorizationRequest.Builder builder = OAuth2AuthorizationRequest.authorizationCode()
                    .authorizationUri((String) data.get("authorizationUri"))
                    .clientId((String) data.get("clientId"))
                    .redirectUri((String) data.get("redirectUri"))
                    .state((String) data.get("state"))
                    .authorizationRequestUri((String) data.get("authorizationRequestUri"));

            if (data.get("scopes") instanceof Iterable) {
                builder.scopes(Set.copyOf((java.util.Collection<String>) data.get("scopes")));
            }
            if (data.get("additionalParameters") instanceof Map) {
                builder.additionalParameters((Map<String, Object>) data.get("additionalParameters"));
            }
            if (data.get("attributes") instanceof Map) {
                builder.attributes(attrs -> attrs.putAll((Map<String, Object>) data.get("attributes")));
            }

            return builder.build();
        } catch (Exception e) {
            logger.warn("Failed to deserialize OAuth2 authorization request cookie", e);
            return null;
        }
    }
}
