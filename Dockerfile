FROM nocobase/nocobase@sha256:3b4318c05292b7fe652f296892624194a7a935af6f14352d3d61287a7f0c3b78
COPY guard-plugin /app/nocobase/node_modules/@local/plugin-tianbao-guard
COPY scripts /opt/tianbao
