# Imagen de la siembra de usuarios e2e. La librería de Postgres se instala
# al construir (con internet); el contenedor después corre en la red
# interna e2e, sin salida a internet.
FROM python:3.12.7-slim
RUN pip install --no-cache-dir "psycopg[binary]==3.2.3"
RUN useradd --create-home sembrador
WORKDIR /app
COPY sembrar.py .
USER sembrador
CMD ["python", "sembrar.py"]
