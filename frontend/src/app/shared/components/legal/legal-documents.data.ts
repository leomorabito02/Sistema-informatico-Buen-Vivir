export type LegalDocumentKey = "terms" | "privacy" | "cookies";

export type LegalSectionIcon =
  | "file-check"
  | "user-check"
  | "scale"
  | "alert-triangle"
  | "help-circle"
  | "building"
  | "file-text"
  | "shield"
  | "lock"
  | "mail"
  | "cookie"
  | "circle-check"
  | "shield-check"
  | "settings";

export interface LegalTextRun {
  text?: string;
  strong?: string;
  em?: string;
  link?: {
    label: string;
    href: string;
    external?: boolean;
  };
}

export type LegalBlock =
  | { type: "paragraph"; runs: LegalTextRun[]; muted?: boolean }
  | { type: "list"; items: LegalTextRun[][] }
  | { type: "table"; headers: string[]; rows: string[][] }
  | { type: "quote"; runs: LegalTextRun[] }
  | {
      type: "info-box";
      rows: {
        label: string;
        value: string;
        href?: string;
        external?: boolean;
      }[];
    }
  | {
      type: "contact-card";
      title: string;
      lines: string[];
      email: string;
    };

export interface LegalSection {
  id: string;
  tocLabel: string;
  heading: string;
  icon: LegalSectionIcon;
  highlight?: "primary" | "earth";
  blocks: LegalBlock[];
}

export interface LegalDocument {
  key: LegalDocumentKey;
  tabLabel: string;
  title: string;
  badge: string;
  subtitle: string;
  lastUpdated: string;
  sections: LegalSection[];
}

const INSTITUTION_SUBTITLE =
  'Centro de Ecología Integral "La Otra Orilla" — Alta Gracia, Provincia de Córdoba';
const LAST_UPDATED = "03 de Septiembre de 2026";
const INSTITUTION_EMAIL = "ceibuenvivir7@gmail.com";

export const LEGAL_DOCUMENTS: Record<LegalDocumentKey, LegalDocument> = {
  terms: {
    key: "terms",
    tabLabel: "Términos y condiciones",
    title: "Términos y condiciones de uso",
    badge: "Normativa institucional y Ley 24.240",
    subtitle: INSTITUTION_SUBTITLE,
    lastUpdated: LAST_UPDATED,
    sections: [
      {
        id: "objeto",
        tocLabel: "1. Objeto y aceptación",
        heading: "1. Objeto y aceptación de los términos",
        icon: "file-check",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Los presentes Términos y Condiciones regulan el acceso y uso de la plataforma digital del ",
              },
              { strong: "Centro de Ecología Integral Buen Vivir" },
              {
                text: ' (Centro Barrial "La Otra Orilla", Alta Gracia, Córdoba).',
              },
            ],
          },
          {
            type: "paragraph",
            runs: [
              {
                text: "Al registrarse o navegar en la plataforma, el usuario acepta de manera plena e incondicional todas las disposiciones contenidas en este documento.",
              },
            ],
          },
        ],
      },
      {
        id: "servicios",
        tocLabel: "2. Gratuidad de los servicios",
        heading: "2. Carácter institucional y gratuidad de los servicios",
        icon: "user-check",
        blocks: [
          {
            type: "paragraph",
            runs: [
              { text: "En conformidad con la " },
              { strong: "Ley N° 24.240 de Defensa del Consumidor" },
              {
                text: " y principios de transparencia institucional, se aclara que los servicios de capacitación, dictado de cursos, inscripción y vinculación laboral brindados a través de esta plataforma son de carácter ",
              },
              { strong: "comunitario e integral" },
              { text: "." },
            ],
          },
        ],
      },
      {
        id: "cuentas",
        tocLabel: "3. Registro y seguridad de cuenta",
        heading: "3. Registro y seguridad de la cuenta",
        icon: "scale",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Para acceder a las funciones de inscripción en cursos y bolsa de empleo, el usuario debe crear una cuenta aportando datos veraces.",
              },
            ],
          },
          {
            type: "list",
            items: [
              [
                { strong: "Responsabilidad de credenciales:" },
                {
                  text: " El usuario es responsable de mantener la confidencialidad de su clave de acceso.",
                },
              ],
              [
                { strong: "Recomendaciones OWASP:" },
                {
                  text: " Se aconseja el uso de contraseñas robustas y no compartir datos de acceso con terceros. El sistema notificará de actividades inusuales cuando corresponda.",
                },
              ],
            ],
          },
        ],
      },
      {
        id: "uso-aceptable",
        tocLabel: "4. Uso aceptable y normas de conducta",
        heading: "4. Uso aceptable y prohibiciones",
        icon: "alert-triangle",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Queda estrictamente prohibido utilizar la plataforma para:",
              },
            ],
          },
          {
            type: "list",
            items: [
              [
                {
                  text: "Introducir virus, malware, scripts maliciosos o realizar intentos de intrusión técnica (SQLi, XSS, escaneo no autorizado).",
                },
              ],
              [
                {
                  text: "Publicar información falsa, difamatoria o ilegítima en ofertas de empleo o perfiles institucionales.",
                },
              ],
              [{ text: "Hacerse pasar por otra persona u organización." }],
            ],
          },
        ],
      },
      {
        id: "propiedad",
        tocLabel: "5. Propiedad intelectual",
        heading: "5. Propiedad intelectual",
        icon: "file-check",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Todos los contenidos de la plataforma, incluyendo marcas, logotipos, materiales didácticos, textos, diseños e íconos, son propiedad exclusiva del Centro de Ecología Integral Buen Vivir o cuentan con la debida autorización para su uso. Queda prohibida su reproducción sin autorización expresa.",
              },
            ],
          },
        ],
      },
      {
        id: "limitacion",
        tocLabel: "6. Limitación de responsabilidad",
        heading: "6. Limitación de responsabilidad",
        icon: "alert-triangle",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "El Centro de Ecología Integral Buen Vivir realizará sus mejores esfuerzos técnicos para garantizar la continuidad del servicio, pero no garantiza la ausencia total de interrupciones derivadas de fallos de conectividad ajenos o mantenimiento programado.",
              },
            ],
          },
        ],
      },
      {
        id: "jurisdiccion",
        tocLabel: "7. Ley aplicable y jurisdicción",
        heading: "7. Ley aplicable y jurisdicción local (Córdoba)",
        icon: "scale",
        highlight: "primary",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Estos Términos y Condiciones se rigen de forma exclusiva por las leyes de la ",
              },
              { strong: "República Argentina" },
              { text: "." },
            ],
          },
          {
            type: "paragraph",
            runs: [
              {
                text: "Para cualquier controversia derivada de la interpretación o cumplimiento del presente contrato, las partes se someten a la jurisdicción de los ",
              },
              { strong: "Tribunales Ordinarios de la Ciudad de Alta Gracia" },
              {
                text: " o, en su defecto, de la Ciudad de Córdoba, renuncian a cualquier otro fuero o jurisdicción que pudiera corresponderles.",
              },
            ],
          },
        ],
      },
      {
        id: "contacto-terms",
        tocLabel: "Contacto institucional",
        heading: "Contacto institucional",
        icon: "help-circle",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Por dudas o inquietudes sobre estos Términos y Condiciones:",
              },
            ],
          },
          {
            type: "contact-card",
            title: "Centro de Ecología Integral Buen Vivir",
            lines: ["Alta Gracia, Provincia de Córdoba, Argentina"],
            email: INSTITUTION_EMAIL,
          },
        ],
      },
    ],
  },
  privacy: {
    key: "privacy",
    tabLabel: "Política de privacidad",
    title: "Política de privacidad y protección de datos personales",
    badge: "Cumplimiento de la Ley 25.326 y directrices OWASP",
    subtitle: INSTITUTION_SUBTITLE,
    lastUpdated: LAST_UPDATED,
    sections: [
      {
        id: "responsable",
        tocLabel: "1. Responsable del tratamiento",
        heading: "1. Responsable del tratamiento de datos",
        icon: "building",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "La aplicación web ",
              },
              { strong: "Buen Vivir" },
              { text: ", accesible en " },
              {
                link: {
                  label: "https://ceibuenvivir.org",
                  href: "https://ceibuenvivir.org",
                },
              },
              {
                text: ", es operada por el ",
              },
              {
                strong:
                  'Centro Barrial "La Otra Orilla" / Centro de Ecología Integral Buen Vivir',
              },
              {
                text: ", domiciliado en la localidad de Alta Gracia, Provincia de Córdoba, República Argentina, responsable del tratamiento de los datos personales recolectados.",
              },
            ],
          },
          {
            type: "paragraph",
            runs: [
              { text: "Correo electrónico oficial de privacidad: " },
              {
                link: {
                  label: INSTITUTION_EMAIL,
                  href: `mailto:${INSTITUTION_EMAIL}`,
                },
              },
            ],
          },
        ],
      },
      {
        id: "marco-legal",
        tocLabel: "2. Marco legal aplicable",
        heading: "2. Marco legal aplicable",
        icon: "file-text",
        blocks: [
          {
            type: "paragraph",
            runs: [
              { text: "La presente política se rige por la " },
              { strong: "Ley de Protección de Datos Personales N° 25.326" },
              {
                text: " de la República Argentina, su Decreto Reglamentario N° 1558/2001, las disposiciones emitidas por la Agencia de Acceso a la Información Pública (AAIP) y la legislación vigente en la Provincia de Córdoba en materia de derechos digitales y protección ciudadana.",
              },
            ],
          },
        ],
      },
      {
        id: "datos-recolectados",
        tocLabel: "3. Datos recolectados y finalidad",
        heading: "3. Datos recolectados, Google OAuth y finalidades",
        icon: "user-check",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "En cumplimiento del principio de minimización de datos de la Ley 25.326 y estándares OWASP, únicamente solicitamos y tratamos la información estrictamente necesaria para brindar las funcionalidades de la plataforma:",
              },
            ],
          },
          {
            type: "list",
            items: [
              [
                { strong: "Datos de identificación y registro:" },
                {
                  text: " Nombre, apellido, DNI (en caso de participantes), correo electrónico y teléfono de contacto.",
                },
              ],
              [
                {
                  strong:
                    "Datos obtenidos mediante Inicio de Sesión con Google (Google OAuth / Firebase Authentication):",
                },
                {
                  text: " Cuando el usuario elige vincular o iniciar sesión con su cuenta de Google, solicitamos únicamente los permisos básicos de identidad (openid, email y profile) para acceder a su dirección de correo electrónico verificada, nombre visible (y foto de perfil si corresponde) e identificador único de cuenta (UID), con el único fin de autenticar su identidad y asociar su cuenta en Buen Vivir sin almacenar su contraseña de Google.",
                },
              ],
              [
                { strong: "Datos de formación y vinculación laboral:" },
                {
                  text: " Inscripciones a cursos y talleres, asistencias, habilidades, currículum vitae y postulaciones a ofertas laborales comunitarias.",
                },
              ],
            ],
          },
          {
            type: "paragraph",
            runs: [{ strong: "Finalidades del tratamiento:" }],
          },
          {
            type: "list",
            items: [
              [
                {
                  text: "Autenticación segura de usuarios, verificación de cuenta y control de acceso por rol (participante, voluntario, docente, empresa o responsable).",
                },
              ],
              [
                {
                  text: "Gestión de inscripciones, materiales educativos y seguimiento pedagógico en cursos y talleres de capacitación.",
                },
              ],
              [
                {
                  text: "Intermediación y postulación a ofertas de inserción laboral en la comunidad de Alta Gracia y zonas aledañas.",
                },
              ],
              [
                {
                  text: "Envío de notificaciones operativas e institucionales relacionadas con la participación del usuario (verificación de correo, códigos 2FA, estado de cuenta o novedades de cursos).",
                },
              ],
            ],
          },
        ],
      },
      {
        id: "comparticion-retencion",
        tocLabel: "4. No cesión, conservación y eliminación",
        heading:
          "4. Uso limitado, terceros proveedores, conservación y eliminación",
        icon: "lock",
        blocks: [
          {
            type: "paragraph",
            runs: [
              { strong: "Uso limitado y no comercialización de datos: " },
              {
                text: "Buen Vivir no vende, alquila ni cede datos personales ni datos de usuario de Google a terceros, redes publicitarias o corredores de datos, ni los utiliza para publicidad dirigida o entrenamiento de modelos de inteligencia artificial. El uso y la transferencia a cualquier otra aplicación de la información recibida de las API de Google cumplirá con la ",
              },
              {
                link: {
                  label:
                    "Política de Datos de Usuario de los Servicios de API de Google",
                  href: "https://developers.google.com/terms/api-services-user-data-policy",
                  external: true,
                },
              },
              {
                text: ", incluidos los requisitos de Uso Limitado.",
              },
            ],
          },
          {
            type: "list",
            items: [
              [
                { strong: "Proveedores de infraestructura:" },
                {
                  text: " Utilizamos servicios de infraestructura esenciales (Google Cloud / Firebase Authentication para autenticación y almacenamiento seguro, y Cloudflare para entrega de la aplicación web), sujetos a acuerdos de confidencialidad y seguridad.",
                },
              ],
              [
                { strong: "Plazo de conservación:" },
                {
                  text: " Los datos personales se conservan únicamente mientras la cuenta del usuario permanezca activa en la plataforma o durante el tiempo necesario para cumplir obligaciones institucionales y legales aplicables.",
                },
              ],
              [
                { strong: "Desvinculación y eliminación de datos:" },
                {
                  text: " El usuario puede desvincular su cuenta de Google en cualquier momento desde la sección Mi Perfil, revocar el acceso desde ",
                },
                {
                  link: {
                    label: "los permisos de su cuenta de Google",
                    href: "https://myaccount.google.com/permissions",
                    external: true,
                  },
                },
                {
                  text: ", o solicitar la baja y eliminación total de su cuenta y datos asociados escribiendo a ",
                },
                {
                  link: {
                    label: INSTITUTION_EMAIL,
                    href: `mailto:${INSTITUTION_EMAIL}`,
                  },
                },
                { text: "." },
              ],
            ],
          },
        ],
      },
      {
        id: "derechos-arco",
        tocLabel: "5. Derechos ARCO",
        heading:
          "5. Derechos ARCO (acceso, rectificación, cancelación y oposición)",
        icon: "shield",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Conforme a lo dispuesto por el Artículo 14 de la Ley N° 25.326, el titular de los datos personales tiene la facultad de ejercer el derecho de acceso a los mismos en forma gratuita a intervalos no inferiores a seis meses, salvo que se acredite un interés legítimo al efecto.",
              },
            ],
          },
          {
            type: "paragraph",
            runs: [
              {
                text: "Asimismo, el usuario podrá solicitar en cualquier momento la ",
              },
              { strong: "rectificación, actualización o supresión" },
              {
                text: " de sus datos de la base de datos institucional enviando una solicitud firmada adjuntando copia de DNI a ",
              },
              {
                link: {
                  label: INSTITUTION_EMAIL,
                  href: `mailto:${INSTITUTION_EMAIL}`,
                },
              },
              { text: "." },
            ],
          },
        ],
      },
      {
        id: "organo-control",
        tocLabel: "6. Órgano de control (AAIP)",
        heading: "6. Órgano de control de la Ley 25.326 (AAIP)",
        icon: "shield",
        highlight: "earth",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Se informa formalmente a los usuarios de la plataforma que:",
              },
            ],
          },
          {
            type: "quote",
            runs: [
              { text: '"La ' },
              { strong: "AGENCIA DE ACCESO A LA INFORMACIÓN PÚBLICA (AAIP)" },
              {
                text: ', en su carácter de Órgano de Control de la Ley N° 25.326, tiene la atribución de atender las denuncias y reclamos que interpongan quienes resulten afectados en sus derechos por incumplimiento de las normas vigentes en materia de protección de datos personales."',
              },
            ],
          },
          {
            type: "info-box",
            rows: [
              {
                label: "Sitio web oficial:",
                value: "www.argentina.gob.ar/aaip",
                href: "https://www.argentina.gob.ar/aaip",
                external: true,
              },
              {
                label: "Dirección:",
                value: "Av. Gaona 2862, Ciudad Autónoma de Buenos Aires",
              },
              {
                label: "Correo electrónico:",
                value: "datospersonales@aaip.gob.ar",
              },
            ],
          },
        ],
      },
      {
        id: "seguridad-owasp",
        tocLabel: "7. Seguridad de la información (OWASP)",
        heading: "7. Medidas de seguridad de la información (OWASP)",
        icon: "lock",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Implementamos estrictas medidas de seguridad técnicas y organizativas para garantizar la confidencialidad, integridad y disponibilidad de la información personal de acuerdo con los estándares internacionales de OWASP:",
              },
            ],
          },
          {
            type: "list",
            items: [
              [
                { strong: "Cifrado en tránsito:" },
                {
                  text: " Transmisión de información protegida mediante protocolo HTTPS y TLS.",
                },
              ],
              [
                { strong: "Almacenamiento seguro:" },
                {
                  text: " Contraseñas procesadas mediante funciones hash criptográficas y salado (salted password hashing), junto con cifrado de datos sensibles en reposo.",
                },
              ],
              [
                { strong: "Control de acceso (RBAC):" },
                {
                  text: " Restricción de acceso a datos según roles de usuario verificados.",
                },
              ],
              [
                { strong: "Sanitización de entradas:" },
                {
                  text: " Consultas parametrizadas para prevenir vulnerabilidades OWASP Top 10 (SQLi, XSS, CSRF).",
                },
              ],
            ],
          },
        ],
      },
      {
        id: "contacto",
        tocLabel: "8. Contacto y consultas",
        heading: "8. Contacto y consultas legales",
        icon: "mail",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Para consultas relacionadas con esta Política de Privacidad o el tratamiento de sus datos personales, contáctenos directamente:",
              },
            ],
          },
          {
            type: "contact-card",
            title: "Centro de Ecología Integral Buen Vivir",
            lines: [
              'Centro Barrial "La Otra Orilla" — Alta Gracia, Córdoba',
              "Teléfonos: +54 9 3547 61 2118 | +54 9 3547 45 6184",
            ],
            email: INSTITUTION_EMAIL,
          },
        ],
      },
    ],
  },
  cookies: {
    key: "cookies",
    tabLabel: "Política de cookies",
    title: "Política de cookies y almacenamiento local",
    badge: "Transparencia digital y OWASP",
    subtitle: INSTITUTION_SUBTITLE,
    lastUpdated: LAST_UPDATED,
    sections: [
      {
        id: "concepto",
        tocLabel: "1. ¿Qué son las Cookies?",
        heading: "1. ¿Qué son las cookies y el almacenamiento local?",
        icon: "cookie",
        blocks: [
          {
            type: "paragraph",
            runs: [
              { text: "Las cookies y el almacenamiento local (" },
              { em: "localStorage" },
              { text: " / " },
              { em: "sessionStorage" },
              {
                text: ") son pequeños archivos de datos que los sitios web almacenan en su navegador para recordar preferencias, mantener sesiones autenticadas de forma segura y mejorar la experiencia de navegación.",
              },
            ],
          },
        ],
      },
      {
        id: "tipos-cookies",
        tocLabel: "2. Cookies que utilizamos",
        heading: "2. Tipos de cookies y almacenamiento utilizados",
        icon: "circle-check",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "En la plataforma del Centro de Ecología Integral Buen Vivir clasificamos los datos almacenados de la siguiente manera:",
              },
            ],
          },
          {
            type: "table",
            headers: ["Categoría", "Propósito", "Duración", "Obligatoria"],
            rows: [
              [
                "Técnicas / esenciales",
                "Mantener la sesión iniciada de usuario de manera segura y gestionar la autenticación en el sistema.",
                "Sesión / persistente",
                "Sí",
              ],
              [
                "Preferencia de Cookies",
                "Guardar la elección del usuario (aceptación o rechazo de cookies opcionales en el banner).",
                "1 año",
                "Sí",
              ],
              [
                "Opcionales / rendimiento",
                "Medición anónima del uso de funciones para optimización de rendimiento de la plataforma.",
                "Persistente",
                "No (configurable)",
              ],
            ],
          },
        ],
      },
      {
        id: "seguridad-owasp",
        tocLabel: "3. Estándares OWASP de seguridad",
        heading: "3. Seguridad y buenas prácticas OWASP",
        icon: "shield-check",
        highlight: "primary",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "En estricto cumplimiento con las recomendaciones del proyecto ",
              },
              { strong: "OWASP (Open Web Application Security Project)" },
              { text: " y las normativas de la Ley 25.326 de Argentina:" },
            ],
          },
          {
            type: "list",
            items: [
              [
                { strong: "Atributo Secure:" },
                {
                  text: " Las cookies de sesión se transmiten únicamente a través de conexiones cifradas HTTPS/TLS.",
                },
              ],
              [
                { strong: "Atributo SameSite (Lax/Strict):" },
                {
                  text: " Previene ataques de falsificación de peticiones entre sitios (Cross-Site Request Forgery - CSRF).",
                },
              ],
              [
                { strong: "Sin rastreadores invasivos:" },
                {
                  text: " No comercializamos ni compartimos información de navegación con redes publicitarias de terceros.",
                },
              ],
            ],
          },
        ],
      },
      {
        id: "gestion",
        tocLabel: "4. Cómo desactivar o gestionar cookies",
        heading: "4. Cómo gestionar o desactivar cookies en su navegador",
        icon: "settings",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "El usuario tiene la libertad de configurar su navegador para aceptar, rechazar o eliminar cookies en cualquier momento:",
              },
            ],
          },
          {
            type: "list",
            items: [
              [
                { strong: "Google Chrome:" },
                {
                  text: " Configuración > Privacidad y seguridad > Cookies y otros datos de sitios.",
                },
              ],
              [
                { strong: "Mozilla Firefox:" },
                {
                  text: " Opciones > Privacidad y Seguridad > Cookies y datos del sitio.",
                },
              ],
              [
                { strong: "Safari:" },
                {
                  text: " Preferencias > Privacidad > Bloquear todas las cookies.",
                },
              ],
              [
                { strong: "Microsoft Edge:" },
                {
                  text: " Configuración > Permisos del sitio > Cookies y datos guardados.",
                },
              ],
            ],
          },
          {
            type: "paragraph",
            muted: true,
            runs: [
              {
                em: "Nota: La desactivación de cookies técnicas esenciales puede afectar el correcto funcionamiento del inicio de sesión y uso del dashboard de la plataforma.",
              },
            ],
          },
        ],
      },
      {
        id: "contacto-cookies",
        tocLabel: "5. Consultas e información",
        heading: "5. Consultas e información de contacto",
        icon: "help-circle",
        blocks: [
          {
            type: "paragraph",
            runs: [
              {
                text: "Si tiene alguna duda sobre nuestra Política de Cookies o sobre el almacenamiento de datos en la plataforma:",
              },
            ],
          },
          {
            type: "contact-card",
            title: "Centro de Ecología Integral Buen Vivir",
            lines: ["Alta Gracia, Provincia de Córdoba, Argentina"],
            email: INSTITUTION_EMAIL,
          },
        ],
      },
    ],
  },
};
