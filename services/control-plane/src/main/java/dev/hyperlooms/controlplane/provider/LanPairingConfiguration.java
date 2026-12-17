package dev.hyperlooms.controlplane.provider;

import java.net.InetAddress;
import java.nio.file.Path;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;

@Configuration(proxyBeanMethods = false)
@ConditionalOnProperty(name = {"hyperlooms.lan-pairing.enabled", "hyperlooms.agent-grpc.enabled",
        "hyperlooms.provider-onboarding.enabled", "hyperlooms.requester-api.enabled"}, havingValue = "true")
class LanPairingConfiguration {

    @Bean(destroyMethod = "close")
    LanPairingServer lanPairingServer(JdbcTemplate jdbc, TransactionTemplate transactions,
            ProviderEnrollmentService enrollment, ProviderIdentityService identities,
            @Value("${hyperlooms.lan-pairing.address}") String address,
            @Value("${hyperlooms.lan-pairing.helper}") String helper,
            @Value("${hyperlooms.agent-grpc.certificate}") String certificate,
            @Value("${hyperlooms.agent-grpc.port}") int port) throws Exception {
        InetAddress ip = InetAddress.getByName(address);
        if (!ip.isSiteLocalAddress() || !ip.getHostAddress().equals(address)) {
            throw new IllegalArgumentException("Pairing requires a private LAN IPv4 address");
        }
        return new LanPairingServer(jdbc, transactions, enrollment, identities, Path.of(helper),
                Path.of(certificate).getParent(), ip, port);
    }
}
