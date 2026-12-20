package org.bhargavguntupalli.tradingsandboxapi.services.impl;

import org.bhargavguntupalli.tradingsandboxapi.dto.UserDto;
import org.bhargavguntupalli.tradingsandboxapi.models.*;
import org.bhargavguntupalli.tradingsandboxapi.repositories.*;
import org.bhargavguntupalli.tradingsandboxapi.services.EmailService;
import org.bhargavguntupalli.tradingsandboxapi.services.NotificationService;
import org.bhargavguntupalli.tradingsandboxapi.services.UserService;

import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.security.core.userdetails.UsernameNotFoundException;

import java.math.BigDecimal;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Optional;
import java.util.UUID;

@Service
public class UserServiceImpl implements UserService {

    private final UserRepository userRepo;
    private final RoleRepository roleRepo;
    private final PasswordEncoder encoder;
    private final EmailVerificationTokenRepository tokenRepo;
    private final PasswordResetTokenRepository passwordResetTokenRepo;
    private final EmailService emailService;
    private final NotificationService notificationService;
    private final HoldingRepository holdingRepo;
    private final TradeRepository tradeRepo;
    private final PendingOrderRepository pendingOrderRepo;
    private final PortfolioSnapshotRepository snapshotRepo;

    public UserServiceImpl(UserRepository userRepo,
                           RoleRepository roleRepo,
                           PasswordEncoder encoder,
                           EmailVerificationTokenRepository tokenRepo,
                           PasswordResetTokenRepository passwordResetTokenRepo,
                           EmailService emailService,
                           NotificationService notificationService,
                           HoldingRepository holdingRepo,
                           TradeRepository tradeRepo,
                           PendingOrderRepository pendingOrderRepo,
                           PortfolioSnapshotRepository snapshotRepo) {
        this.userRepo = userRepo;
        this.roleRepo = roleRepo;
        this.encoder  = encoder;
        this.tokenRepo = tokenRepo;
        this.passwordResetTokenRepo = passwordResetTokenRepo;
        this.emailService = emailService;
        this.notificationService = notificationService;
        this.holdingRepo = holdingRepo;
        this.tradeRepo = tradeRepo;
        this.pendingOrderRepo = pendingOrderRepo;
        this.snapshotRepo = snapshotRepo;
    }

    @Override
    @Transactional
    public UserDto registerNewUser(UserDto dto) {
        Optional<User> existingByEmail = userRepo.findByEmail(dto.getEmail());
        if (existingByEmail.isPresent()) {
            User existing = existingByEmail.get();
            if (existing.isEmailVerified()) {
                throw new IllegalArgumentException("Email already in use");
            }
            userRepo.delete(existing);
            userRepo.flush();
        }

        RoleEntity defaultRole = roleRepo.findByName(Role.ROLE_USER)
                .orElseThrow(() -> new IllegalStateException("ROLE_USER not found"));

        String baseUsername = dto.getEmail().substring(0, dto.getEmail().indexOf('@'));
        String username = ensureUniqueUsername(baseUsername);

        User u = new User();
        u.setUsername(username);
        u.setPassword(encoder.encode(dto.getPassword()));
        u.setEmail(dto.getEmail());
        u.setFirstName(dto.getFirstName());
        u.setLastName(dto.getLastName());
        u.setThemePreference(Theme.LIGHT);
        u.setCashBalance(BigDecimal.valueOf(100_000.00));
        u.setRole(defaultRole);
        u.setEmailVerified(false);

        User saved = userRepo.save(u);

        String token = createVerificationToken(saved);
        emailService.sendVerificationEmail(saved, token);

        return toDto(saved);
    }

    @Override
    @Transactional
    public void verifyEmail(String token) {
        EmailVerificationToken vt = tokenRepo.findByToken(token)
                .orElseThrow(() -> new IllegalArgumentException("Invalid verification token"));

        if (vt.isUsed()) {
            throw new IllegalArgumentException("This verification link has already been used");
        }

        if (vt.getExpiresAt().isBefore(Instant.now())) {
            throw new IllegalArgumentException("Verification link has expired. Please request a new one.");
        }

        vt.setUsed(true);
        tokenRepo.save(vt);

        User user = vt.getUser();
        user.setEmailVerified(true);
        userRepo.save(user);

        notificationService.createNotification(user, NotificationType.ACCOUNT_VERIFIED,
                "Email Verified", "Your email has been verified successfully. Welcome to TradingSandbox!",
                null, null);

        notificationService.createNotification(user, NotificationType.WELCOME,
                "Welcome to TradingSandbox!",
                "You've been given $100,000 in virtual cash to start trading. Search for stocks and start building your portfolio!",
                null, null);
    }

    @Override
    @Transactional
    public void resendVerification(String email) {
        User user = userRepo.findByEmail(email)
                .orElseThrow(() -> new IllegalArgumentException("No account found with that email"));

        if (user.isEmailVerified()) {
            throw new IllegalArgumentException("Email is already verified");
        }

        String token = createVerificationToken(user);
        emailService.sendVerificationEmail(user, token);
    }

    @Override
    @Transactional(readOnly = true)
    public UserDto getUserDtoByUsername(String username) {
        User u = userRepo.findByUsername(username).orElseThrow(() -> new UsernameNotFoundException(username));
        return toDto(u);
    }

    @Override
    @Transactional
    public UserDto updateProfile(String username, UserDto dto) {
        User u = userRepo.findByUsername(username).orElseThrow(() -> new UsernameNotFoundException(username));

        if (dto.getUsername() != null && !dto.getUsername().equals(username)) {
            if (userRepo.findByUsername(dto.getUsername()).isPresent()) {
                throw new IllegalArgumentException("Username already in use");
            }
            u.setUsername(dto.getUsername());
        }

        u.setEmail(dto.getEmail());
        u.setFirstName(dto.getFirstName());
        u.setLastName(dto.getLastName());

        User saved = userRepo.save(u);
        return toDto(saved);
    }

    @Override
    @Transactional
    public UserDto creditBalance(String username, BigDecimal amount) {
        User u = userRepo.findByUsername(username).orElseThrow(() -> new UsernameNotFoundException(username));
        u.setCashBalance(u.getCashBalance().add(amount));
        User saved = userRepo.save(u);
        return toDto(saved);
    }

    @Override
    @Transactional
    public UserDto debitBalance(String username, BigDecimal amount) {
        User u = userRepo.findByUsername(username).orElseThrow(() -> new UsernameNotFoundException(username));

        if (u.getCashBalance().compareTo(amount) < 0) {
            throw new IllegalArgumentException("Insufficient funds");
        }

        u.setCashBalance(u.getCashBalance().subtract(amount));
        User saved = userRepo.save(u);
        return toDto(saved);
    }

    @Override
    @Transactional
    public UserDto toggleTheme(String username) {
        User u = userRepo.findByUsername(username).orElseThrow(() -> new UsernameNotFoundException(username));
        Theme next = u.getThemePreference() == Theme.LIGHT ? Theme.DARK : Theme.LIGHT;
        u.setThemePreference(next);
        User saved = userRepo.save(u);
        return toDto(saved);
    }

    @Override
    @Transactional
    public void requestPasswordReset(String email) {
        User user = userRepo.findByEmail(email)
                .orElseThrow(() -> new IllegalArgumentException("No account found with that email"));

        String tokenStr = UUID.randomUUID().toString();
        PasswordResetToken prt = new PasswordResetToken();
        prt.setToken(tokenStr);
        prt.setUser(user);
        prt.setExpiresAt(Instant.now().plus(1, ChronoUnit.HOURS));
        prt.setUsed(false);
        passwordResetTokenRepo.save(prt);

        notificationService.createNotification(user, NotificationType.PASSWORD_RESET,
                "Password Reset Requested",
                "Use this token to reset your password: " + tokenStr +
                        ". This token expires in 1 hour.",
                null, null);
    }

    @Override
    @Transactional
    public void resetPassword(String token, String newPassword) {
        PasswordResetToken prt = passwordResetTokenRepo.findByToken(token)
                .orElseThrow(() -> new IllegalArgumentException("Invalid reset token"));

        if (prt.isUsed()) {
            throw new IllegalArgumentException("This reset token has already been used");
        }

        if (prt.getExpiresAt().isBefore(Instant.now())) {
            throw new IllegalArgumentException("Reset token has expired. Please request a new one.");
        }

        prt.setUsed(true);
        passwordResetTokenRepo.save(prt);

        User user = prt.getUser();
        user.setPassword(encoder.encode(newPassword));
        userRepo.save(user);
    }

    @Override
    @Transactional
    public void resetAccount(String username) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        holdingRepo.deleteAllByUser(user);
        tradeRepo.deleteAllByUser(user);
        pendingOrderRepo.deleteAllByUser(user);
        snapshotRepo.deleteAllByUser(user);

        user.setCashBalance(BigDecimal.valueOf(100_000.00));
        userRepo.save(user);

        notificationService.createNotification(user, NotificationType.ACCOUNT_RESET,
                "Account Reset",
                "Your account has been reset. Your cash balance is now $100,000.00 and all holdings, trades, and orders have been cleared.",
                null, null);
    }

    @Override
    @Transactional
    public UserDto completeProfile(String currentUsername, String newUsername) {
        User user = userRepo.findByUsername(currentUsername)
                .orElseThrow(() -> new UsernameNotFoundException(currentUsername));

        if (newUsername == null || newUsername.isBlank()) {
            throw new IllegalArgumentException("Username is required");
        }

        String trimmed = newUsername.trim();
        if (trimmed.length() < 3) {
            throw new IllegalArgumentException("Username must be at least 3 characters");
        }
        if (trimmed.length() > 30) {
            throw new IllegalArgumentException("Username must be 30 characters or fewer");
        }
        if (!trimmed.matches("^[a-zA-Z0-9_.-]+$")) {
            throw new IllegalArgumentException("Username can only contain letters, numbers, underscores, hyphens, and dots");
        }

        // Check uniqueness only if the username is actually changing
        if (!trimmed.equals(currentUsername)) {
            if (userRepo.findByUsername(trimmed).isPresent()) {
                throw new IllegalArgumentException("Username already taken");
            }
            user.setUsername(trimmed);
        }

        user.setProfileComplete(true);
        User saved = userRepo.save(user);
        return toDto(saved);
    }

    private UserDto toDto(User u) {
        UserDto dto = new UserDto();
        dto.setId(u.getId());
        dto.setUsername(u.getUsername());
        dto.setEmail(u.getEmail());
        dto.setFirstName(u.getFirstName());
        dto.setLastName(u.getLastName());
        dto.setEmailVerified(u.isEmailVerified());
        dto.setThemePreference(u.getThemePreference().name());
        dto.setCashBalance(u.getCashBalance());
        dto.setAuthProvider(u.getAuthProvider().name());
        dto.setProfileComplete(u.isProfileComplete());
        return dto;
    }

    private String ensureUniqueUsername(String base) {
        String candidate = base;
        int suffix = 1;
        while (userRepo.findByUsername(candidate).isPresent()) {
            candidate = base + suffix++;
        }
        return candidate;
    }

    private String createVerificationToken(User user) {
        String tokenStr = UUID.randomUUID().toString();
        EmailVerificationToken vt = new EmailVerificationToken();
        vt.setToken(tokenStr);
        vt.setUser(user);
        vt.setExpiresAt(Instant.now().plus(24, ChronoUnit.HOURS));
        vt.setUsed(false);
        tokenRepo.save(vt);
        return tokenStr;
    }
}
