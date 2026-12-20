package org.bhargavguntupalli.tradingsandboxapi.repositories;

import jakarta.persistence.LockModeType;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import java.util.List;
import java.util.Optional;

public interface UserRepository extends JpaRepository<User, Long> {
    Optional<User> findByUsername(String username);
    Optional<User> findByEmail(String email);
    Optional<User> findByGoogleId(String googleId);
    void deleteByEmailAndEmailVerifiedFalse(String email);

    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("SELECT u FROM User u WHERE u.username = :username")
    Optional<User> findByUsernameForUpdate(@Param("username") String username);

    @Query("SELECT DISTINCT u FROM User u WHERE EXISTS (SELECT h FROM Holding h WHERE h.user = u)")
    List<User> findUsersWithHoldings();
}
