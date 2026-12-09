package org.bhargavguntupalli.tradingsandboxapi.services;

import org.bhargavguntupalli.tradingsandboxapi.dto.NotificationDto;
import org.bhargavguntupalli.tradingsandboxapi.models.NotificationType;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.springframework.data.domain.Page;

public interface NotificationService {
    void createNotification(User user, NotificationType type, String title, String message, Long referenceId, String referenceType);
    Page<NotificationDto> getNotifications(String username, int page, int size);
    long getUnreadCount(String username);
    void markAsRead(String username, Long notificationId);
    void markAllAsRead(String username);
}
