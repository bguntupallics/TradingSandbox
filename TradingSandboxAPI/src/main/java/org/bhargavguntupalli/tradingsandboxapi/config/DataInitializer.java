package org.bhargavguntupalli.tradingsandboxapi.config;

import org.bhargavguntupalli.tradingsandboxapi.models.Role;
import org.bhargavguntupalli.tradingsandboxapi.models.RoleEntity;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.bhargavguntupalli.tradingsandboxapi.repositories.RoleRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.CommandLineRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.security.crypto.password.PasswordEncoder;

@Configuration
public class DataInitializer {

    private static final Logger logger = LoggerFactory.getLogger(DataInitializer.class);

    @Bean
    CommandLineRunner init(
            RoleRepository roleRepo,
            UserRepository userRepo,
            PasswordEncoder encoder,
            @Value("${admin.username}") String adminUsername,
            @Value("${admin.password}") String adminPassword,
            @Value("${admin.email}") String adminEmail,
            @Value("${admin.first-name}") String adminFirstName,
            @Value("${admin.last-name}") String adminLastName
    ) {
        return args -> {
            // seed ROLE_USER and ROLE_ADMIN
            for (Role r : Role.values()) {
                roleRepo.findByName(r)
                        .orElseGet(() -> roleRepo.save(new RoleEntity(r)));
            }

            // now seed the admin user
            if (userRepo.findByUsername(adminUsername).isEmpty()) {
                User admin = new User();
                admin.setUsername(adminUsername);
                admin.setPassword(encoder.encode(adminPassword));
                admin.setEmail(adminEmail);
                admin.setFirstName(adminFirstName);
                admin.setLastName(adminLastName);
                admin.setEmailVerified(true);

                RoleEntity adminRole = roleRepo.findByName(Role.ROLE_ADMIN)
                        .orElseThrow();
                admin.setRole(adminRole);

                userRepo.save(admin);
                logger.info("Admin created --> {}", adminUsername);
            }
        };
    }
}
