package dev.hyperlooms.controlplane.provider;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.Mockito.mock;

import java.util.UUID;

import org.junit.jupiter.api.Test;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;

class WindowsDirectMlTestOperatorServiceTest {
    @Test
    void testCommandsAreDisabledByDefault() {
        var service = new WindowsDirectMlTestOperatorService(mock(JdbcTemplate.class),
                mock(TransactionTemplate.class), false);
        assertThrows(IllegalStateException.class,
                () -> service.registerRecipe("sha256:" + "a".repeat(64)));
        assertThrows(IllegalStateException.class,
                () -> service.enableNode(UUID.randomUUID(), "GPU-test"));
    }

    @Test
    void rejectsInvalidRecipeDigestBeforeAnyDatabaseWrite() {
        var service = new WindowsDirectMlTestOperatorService(mock(JdbcTemplate.class),
                mock(TransactionTemplate.class), true);
        assertThrows(IllegalArgumentException.class, () -> service.registerRecipe("sha256:wrong"));
    }
}
