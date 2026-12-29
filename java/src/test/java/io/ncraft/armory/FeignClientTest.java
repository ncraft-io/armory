package io.ncraft.armory;

import feign.Feign;
import feign.Request;
import feign.Response;
import io.ncraft.armory.auth.User;
import io.ncraft.armory.auth.v1.AuthingHttp;
import io.ncraft.armory.auth.v1.FeignClientConfig;
import io.ncraft.armory.auth.v1.factory.AuthingHttpFallbackFactory;
import io.ncraft.armory.file.v1.FileHttp;
import io.ncraft.armory.file.v1.factory.FileHttpFallbackFactory;
import io.ncraft.armory.unitable.v1.UnitableHttp;
import io.ncraft.armory.unitable.v1.factory.UnitableHttpFallbackFactory;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;
import org.junit.jupiter.api.Test;
import org.mojolang.mojo.core.ErrorCodes;
import org.springframework.cloud.openfeign.FeignClient;
import org.springframework.cloud.openfeign.support.SpringMvcContract;

import static org.junit.jupiter.api.Assertions.*;

class FeignClientTest {
    @Test
    void springParsesAllThreeClients() {
        for (Class<?> type : List.of(AuthingHttp.class, FileHttp.class, UnitableHttp.class)) {
            FeignClient client = type.getAnnotation(FeignClient.class);
            assertEquals(type.getPackageName() + ".FeignClientConfig", client.configuration()[0].getName());
            assertEquals(type.getDeclaredMethods().length,
                    new SpringMvcContract().parseAndValidateMetadata(type).size());
        }
    }

    private AuthingHttp client(Consumer<Request> verify, String json) {
        FeignClientConfig config = new FeignClientConfig();
        return Feign.builder().contract(new SpringMvcContract())
                .encoder(config.feignEncoder()).decoder(config.feignDecoder())
                .client((request, options) -> {
                    verify.accept(request);
                    return Response.builder().request(request).status(200).reason("OK")
                            .headers(Map.of("Content-Type", List.of("application/json")))
                            .body(json, StandardCharsets.UTF_8).build();
                }).target(AuthingHttp.class, "http://armory.invalid");
    }

    @Test
    void pathAndProtobufResponse() {
        var result = client(req -> assertEquals("http://armory.invalid/armory/auth/v1/users/u1", req.url()),
                "{\"code\":\"0\",\"data\":{\"id\":\"u1\",\"name\":\"张三\"}}").getUser("u1");
        assertEquals(0, result.getCode());
        assertEquals("张三", result.getData().getName());
    }

    @Test
    void ncraftErrorDoesNotCreateAnEmptyUser() {
        var result = client(req -> {}, "{\"code\":\"400\",\"message\":\"Invalid Arguments\",\"data\":null}")
                .getUser("missing");
        assertEquals(400, result.getCode());
        assertEquals("Invalid Arguments", result.getMessage());
        assertNull(result.getData());
    }

    @Test
    void batchRequestAndVersionedResponse() {
        var result = client(req -> {
            assertEquals("POST", req.httpMethod().name());
            assertTrue(req.url().endsWith("/users:batch?domain=team"));
            assertEquals("[{\"id\":\"u1\"}]", new String(req.body(), StandardCharsets.UTF_8).replaceAll("\\s", ""));
        }, "{\"data\":{\"users\":[{\"id\":\"u1\"}]}}")
                .batchCreateUsers("team", List.of(User.newBuilder().setId("u1").build()));
        assertEquals("u1", result.getData().getUsers(0).getId());
    }

    @Test
    void paginationPreservesMetadata() {
        var page = client(req -> assertTrue(req.url().contains("page_size=5")),
                "{\"data\":[{\"id\":\"u1\"}],\"totalCount\":8,\"nextPageToken\":\"next\"}")
                .listUser("team", 5, null, 0, null, null, null, false);
        assertEquals(8, page.getTotalCount());
        assertEquals("next", page.getNextPageToken());
        assertEquals("u1", page.getData().get(0).getId());
    }

    @Test
    void batchFallbacksReturnErrors() {
        var failure = new IllegalStateException("offline");
        var expected = ErrorCodes.INTERNAL_ERROR.getCode();
        var auth = new AuthingHttpFallbackFactory().create(failure);
        assertEquals(expected, auth.batchCreateUsers("team", List.of()).getCode());
        assertEquals(expected, auth.listUser("team", 1, null, 0, null, null, null, false).getCode());
        assertEquals(expected, new FileHttpFallbackFactory().create(failure).batchCreateFile(List.of()).getCode());
        assertEquals(expected, new UnitableHttpFallbackFactory().create(failure)
                .batchGetRow("db", "table", List.of("k")).getCode());
    }
}
