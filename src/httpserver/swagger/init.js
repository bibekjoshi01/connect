window.addEventListener("load", function () {
  window.ui = SwaggerUIBundle({
    urls: [
      { name: "Accounts v1", url: "/docs/openapi/accounts-v1.yaml" },
      { name: "Health and metrics", url: "/docs/openapi/health-v1.yaml" }
    ],
    dom_id: "#swagger-ui",
    deepLinking: true,
    validatorUrl: null,
    persistAuthorization: false,
    queryConfigEnabled: false,
    presets: [SwaggerUIBundle.presets.apis, SwaggerUIStandalonePreset],
    layout: "StandaloneLayout"
  });
});
