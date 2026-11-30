package dev.hyperlooms.controlplane.provider;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import org.junit.jupiter.api.Test;

class ProviderNodeNamingServiceTest {

    @Test
    void normalizesOwnerLabelsWithoutChangingNodeIdentity() {
        assertEquals("Studio RX 6500M", ProviderNodeNamingService.normalize("  Studio   RX 6500M  "));
        assertEquals("Équipe GPU", ProviderNodeNamingService.normalize("E\u0301quipe GPU"));
    }

    @Test
    void rejectsBlankLongAndControlCharacterLabels() {
        for (String invalid : new String[] {"", "  ", "x".repeat(49), "line\nbreak", "\u202Ereversed"}) {
            assertThrows(IllegalArgumentException.class,
                    () -> ProviderNodeNamingService.normalize(invalid));
        }
        assertThrows(IllegalArgumentException.class, () -> ProviderNodeNamingService.normalize(null));
    }
}
