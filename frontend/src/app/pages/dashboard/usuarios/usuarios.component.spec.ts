import {
  ComponentFixture,
  TestBed,
  fakeAsync,
  tick,
} from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { Router } from "@angular/router";
import { Subject, of, throwError } from "rxjs";
import { ConfirmationService, MessageService } from "primeng/api";
import {
  DashboardUser,
  UsuariosComponent,
  evaluatePasswordRequirements,
  validateNewParticipant,
  validateNewUserForm,
} from "./usuarios.component";
import { AuthService } from "../../../services/auth.service";
import { UsersService } from "../../../services/users.service";
import { EducationService } from "../../../services/education.service";
import { ContenidosService } from "../../../services/contenidos.service";
import { JobOfferService } from "../../../services/job-offer.service";
import { RxResumeService } from "../../../services/rxresume.service";
import { UserDataReportService } from "../../../services/user-data-report.service";
import { MeResponse, User } from "../../../core/models/auth.model";

function apiUser(overrides: Partial<User>): User {
  return {
    user_id: "u",
    first_name: "",
    last_name: "",
    email: "",
    phone: "",
    status: "active",
    role_id: "role_participant",
    twofa_enabled: false,
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

function row(overrides: Partial<DashboardUser>): DashboardUser {
  return {
    id: "u",
    name: "",
    email: "",
    phone: "",
    role: "Participante",
    status: "Activo",
    ...overrides,
  };
}

describe("UsuariosComponent", () => {
  let component: UsuariosComponent;
  let fixture: ComponentFixture<UsuariosComponent>;
  let authService: jasmine.SpyObj<AuthService>;
  let usersService: jasmine.SpyObj<UsersService>;
  let education: jasmine.SpyObj<EducationService>;
  let contenidosService: jasmine.SpyObj<ContenidosService>;
  let jobOfferService: jasmine.SpyObj<JobOfferService>;
  let rxResumeService: jasmine.SpyObj<RxResumeService>;
  let userDataReportService: jasmine.SpyObj<UserDataReportService>;

  const admin: MeResponse = {
    user: apiUser({ user_id: "admin-1" }),
    role_id: "role_admin",
  };

  const mockUsers: DashboardUser[] = [
    row({
      id: "1",
      name: "Alice",
      email: "alice@example.com",
      phone: "111",
      role: "Responsable",
    }),
    row({
      id: "2",
      name: "Bob",
      email: "bob@example.com",
      phone: "222",
      role: "Docente",
    }),
    row({
      id: "3",
      name: "David",
      email: "david@example.com",
      phone: "444",
      role: "Voluntario",
    }),
    row({
      id: "4",
      name: "Eve",
      email: "eve@example.com",
      phone: "555",
      role: "Participante",
    }),
  ];

  function setup(me: MeResponse | null, users: User[] | null) {
    authService = jasmine.createSpyObj<AuthService>("AuthService", [
      "isAuthenticated",
    ]);
    usersService = jasmine.createSpyObj<UsersService>("UsersService", [
      "listUsers",
      "createUser",
      "getUserProfile",
      "updateUser",
      "updateRoleData",
      "deleteUser",
      "setApproval",
      "getParticipantDocuments",
      "uploadParticipantDocument",
      "updateParticipantDocument",
      "deleteParticipantDocument",
      "downloadParticipantDocument",
    ]);
    usersService.getParticipantDocuments.and.returnValue(of([]));
    usersService.uploadParticipantDocument.and.returnValue(
      of({ id: "pdoc-1", name: "doc1.pdf" }),
    );
    usersService.updateParticipantDocument.and.returnValue(
      of({ id: "pdoc-1", name: "doc1_edit.pdf" }),
    );
    usersService.deleteParticipantDocument.and.returnValue(
      of({ success: true }),
    );
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "getParticipantEnrollments",
      "getTeacherCourses",
      "getParticipantPersonalAttendance",
    ]);
    education.getParticipantPersonalAttendance.and.returnValue(
      of({
        participanteId: "part-1",
        resumenCentro: { total: 0, presentes: 0, ausentes: 0, porcentaje: 0 },
        asistenciaCentro: [],
        resumenCursos: {
          cursosTotal: 0,
          actividadesTotal: 0,
          actividadesEntregadas: 0,
          porcentaje: 0,
        },
        cursos: [],
      }),
    );
    rxResumeService = jasmine.createSpyObj<RxResumeService>("RxResumeService", [
      "getUserResumeByAdmin",
      "uploadUserPictureByAdmin",
    ]);
    userDataReportService = jasmine.createSpyObj<UserDataReportService>(
      "UserDataReportService",
      ["exportUserDataByStaff"],
    );
    userDataReportService.exportUserDataByStaff.and.resolveTo();
    rxResumeService.getUserResumeByAdmin.and.returnValue(
      of({ data: { basics: { picture: "" } } } as any),
    );
    rxResumeService.uploadUserPictureByAdmin.and.returnValue(
      of({ data: { basics: { picture: "" } } } as any),
    );
    authService.isAuthenticated.and.returnValue(
      me ? of(me) : throwError(() => new Error("sin sesión")),
    );
    usersService.listUsers.and.returnValue(
      users ? of(users) : throwError(() => new Error("auth caído")),
    );
    education.getParticipantEnrollments.and.returnValue(of([]));
    education.getTeacherCourses.and.returnValue(of([]));
    contenidosService = jasmine.createSpyObj<ContenidosService>(
      "ContenidosService",
      ["listar"],
    );
    contenidosService.listar.and.returnValue(of([]));
    jobOfferService = jasmine.createSpyObj<JobOfferService>("JobOfferService", [
      "getOffers",
    ]);
    jobOfferService.getOffers.and.returnValue(of([]));
    spyOn(console, "error");

    TestBed.configureTestingModule({
      imports: [UsuariosComponent, NoopAnimationsModule],
      providers: [
        { provide: AuthService, useValue: authService },
        { provide: UsersService, useValue: usersService },
        { provide: EducationService, useValue: education },
        { provide: ContenidosService, useValue: contenidosService },
        { provide: JobOfferService, useValue: jobOfferService },
        { provide: RxResumeService, useValue: rxResumeService },
        { provide: UserDataReportService, useValue: userDataReportService },
      ],
    });

    fixture = TestBed.createComponent(UsuariosComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  }

  /** Espía de los toasts (MessageService propio del componente). */
  function spyToasts(): jasmine.Spy {
    return spyOn(fixture.debugElement.injector.get(MessageService), "add");
  }

  /** Acepta en el acto la confirmación que pida el componente. */
  function autoConfirm(): jasmine.Spy {
    const confirm = fixture.debugElement.injector.get(ConfirmationService);
    return spyOn(confirm, "confirm").and.callFake((c: any) => {
      c.accept();
      return confirm;
    });
  }

  it("maps API users to rows and loads their courses in one batch", () => {
    setup(admin, [
      apiUser({
        user_id: "u1",
        first_name: "Ana",
        last_name: "Pérez",
        email: "ana@x.com",
        phone: "123",
        role_id: "role_admin",
      }),
      apiUser({
        user_id: "u2",
        email: "solo@mail.com",
        role_id: "role_teacher",
        status: "blocked",
      }),
      apiUser({ user_id: "u3", first_name: "Vol", role_id: "role_volunteer" }),
      apiUser({ user_id: "u4", first_name: "Emp", role_id: "role_company" }),
      apiUser({ user_id: "u5", first_name: "Par", role_id: "" }),
    ]);

    expect(component.currentUserId).toBe("admin-1");
    expect(component.isVolunteerOnly).toBeFalse();
    expect(component.users.map((u) => u.role)).toEqual([
      "Responsable",
      "Docente",
      "Voluntario",
      "Empresa",
      "Participante",
    ]);
    expect(component.users[0]).toEqual(
      jasmine.objectContaining({
        id: "u1",
        name: "Ana Pérez",
        phone: "123",
        status: "Activo",
      }),
    );
    expect(component.users[1].name).toBe("solo@mail.com");
    expect(component.users[1].status).toBe("Bloqueado");
    expect(component.users[2].phone).toBe("-");
    expect(component.filteredUsers).toHaveSize(5);
  });

  it("shows a table-styled skeleton while loading users", () => {
    setup(admin, []);
    const pendingUsers$ = new Subject<User[]>();
    usersService.listUsers.and.returnValue(pendingUsers$);

    component.reload();
    fixture.detectChanges();

    expect(component.loading).toBeTrue();
    expect(
      fixture.nativeElement.querySelectorAll(".table-skeleton tbody tr"),
    ).toHaveSize(6);

    pendingUsers$.next([apiUser({ user_id: "u1", first_name: "Ana" })]);
    pendingUsers$.complete();
    fixture.detectChanges();

    expect(component.loading).toBeFalse();
    expect(fixture.nativeElement.querySelector(".table-skeleton")).toBeNull();
  });

  it("shows an empty list when the API returns nothing", () => {
    setup(admin, []);
    expect(component.users).toEqual([]);
  });

  it("shows the error state when the API fails, and retries", () => {
    setup(admin, null);
    expect(component.users).toEqual([]);
    expect(component.loading).toBeFalse();
    expect(component.loadError).toBe("auth caído");
    expect(
      fixture.nativeElement.querySelector("app-error-state"),
    ).not.toBeNull();

    usersService.listUsers.and.returnValue(of([apiUser({ user_id: "u1" })]));
    component.reload();
    expect(component.loadError).toBe("");
    expect(component.users).toHaveSize(1);
  });

  it("still loads users when the session check fails", () => {
    setup(null, [apiUser({ user_id: "u1", first_name: "Ana" })]);
    expect(usersService.listUsers).toHaveBeenCalled();
    expect(component.users).toHaveSize(1);
  });

  it("asks the backend for the search text after typing stops", fakeAsync(() => {
    setup(admin, []);
    usersService.listUsers.calls.reset();

    component.searchTerm = "ali";
    component.buscar();
    component.searchTerm = "alice";
    component.buscar();
    tick(299);
    expect(usersService.listUsers).not.toHaveBeenCalled();

    tick(1);
    expect(usersService.listUsers).toHaveBeenCalledOnceWith({ q: "alice" });
  }));

  it("filters by the selected role", () => {
    setup(admin, []);
    component.users = mockUsers;

    component.selectedRole = "Docente";
    component.filterUsers();
    expect(component.filteredUsers.map((u) => u.name)).toEqual(["Bob"]);
  });

  it("only shows participants to a volunteer", () => {
    setup({ user: apiUser({ role_id: "role_volunteer" }) }, []);
    expect(component.isVolunteerOnly).toBeTrue();

    component.users = mockUsers;
    component.filterUsers();
    expect(component.filteredUsers.map((u) => u.name)).toEqual(["Eve"]);
  });

  it("detects pending role approvals", () => {
    setup(admin, []);
    expect(component.isRolePending("pending")).toBeTrue();
    expect(component.isRolePending("Pendiente")).toBeTrue();
    expect(component.isRolePending("approved")).toBeFalse();
    expect(component.isRolePending(undefined)).toBeFalse();
  });

  it("offers the admin role only to admins when creating a user", () => {
    setup(admin, []);
    component.openNewUserModal();
    expect(component.showNewUserModal).toBeTrue();
    expect(component.availableNewRoles).toContain("role_admin");

    component.isVolunteerOnly = true;
    component.openNewUserModal();
    expect(component.availableNewRoles).not.toContain("role_admin");
  });

  it("creates a user and reloads the list", () => {
    setup(admin, []);
    const toasts = spyToasts();
    usersService.createUser.and.returnValue(of({}));

    component.createUser();
    expect(usersService.createUser).not.toHaveBeenCalled(); // faltan datos
    expect(toasts).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "warn",
        detail: "Completar todos los campos obligatorios para continuar",
      }),
    );

    // HU-07 y HU-01: participante sin Gmail, DNI ni dirección no se crea.
    component.newUserForm = {
      first_name: "Ana",
      last_name: "Paz",
      email: "n@u.com",
      phone: "3511234567",
      password: "Clave123!",
      role_id: "role_participant",
    };
    component.createUser();
    expect(usersService.createUser).not.toHaveBeenCalled();

    component.newUserForm = {
      ...component.newUserForm,
      email: "n@gmail.com",
      dni: "30111222",
      address: "San Martín 100",
    };
    component.showNewUserModal = true;
    component.createUser();

    expect(usersService.createUser).toHaveBeenCalledWith(
      jasmine.objectContaining({
        first_name: "Ana",
        last_name: "Paz",
        email: "n@gmail.com",
        phone: "3511234567",
        role_id: "role_participant",
        dni: "30111222",
        address: "San Martín 100",
      }),
    );
    expect(component.showNewUserModal).toBeFalse();
    expect(usersService.listUsers).toHaveBeenCalledTimes(2);
    expect(toasts).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "success",
        detail: "Usuario creado correctamente",
      }),
    );
  });

  it("shows the backend message when creating a user fails", () => {
    setup(admin, []);
    const toasts = spyToasts();
    usersService.createUser.and.returnValue(
      throwError(() => new Error("ya existe una cuenta")),
    );
    component.newUserForm = {
      first_name: "Ana",
      last_name: "Paz",
      email: "n@u.com",
      phone: "3511234567",
      password: "Clave123!",
      role_id: "role_admin",
    };

    component.createUser();

    expect(toasts).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "error",
        detail: "ya existe una cuenta",
      }),
    );
  });

  it("toggles new-user password visibility and resets state when reopening modal", () => {
    // Arrange
    setup(admin, []);
    component.openNewUserModal();
    expect(component.showNewUserPassword).toBeFalse();

    // Act
    component.toggleNewUserPasswordVisibility();

    // Assert
    expect(component.showNewUserPassword).toBeTrue();

    // Act
    component.openNewUserModal();

    // Assert
    expect(component.showNewUserPassword).toBeFalse();
  });

  it("uses the role carousel including Responsable for admins and only Participante for volunteers", () => {
    // Arrange
    setup(admin, []);
    component.openNewUserModal();

    // Assert
    const adminCard = component.availableNewRoleCards.find(
      (r) => r.value === "role_admin",
    );
    expect(adminCard?.label).toBe("Responsable");
    expect(component.newUserForm.role_id).toBe("role_participant");
    expect(component.availableNewRoleCards).toBe(
      component.availableNewRoleCards,
    );

    // Act - select Responsable via carousel output handler
    component.onNewUserRoleSelected("role_admin");

    // Assert
    expect(component.newUserForm.role_id).toBe("role_admin");
    expect(component.newUserTouched.role_id).toBeTrue();

    // Act - volunteer only sees Participante card
    component.isVolunteerOnly = true;
    component.openNewUserModal();

    // Assert
    expect(component.availableNewRoleCards.map((r) => r.value)).toEqual([
      "role_participant",
    ]);
    expect(component.newUserForm.role_id).toBe("role_participant");
  });

  it("blocks user creation when password, phone, or name constraints fail", () => {
    // Arrange
    setup(admin, []);
    const toasts = spyToasts();
    component.openNewUserModal();
    component.newUserForm = {
      first_name: "A",
      last_name: "Paz",
      email: "admin@empresa.com",
      phone: "abc123",
      password: "weak",
      role_id: "role_admin",
    };

    // Act
    component.createUser();

    // Assert
    expect(usersService.createUser).not.toHaveBeenCalled();
    expect(component.isNewUserFormValid).toBeFalse();
    expect(toasts).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "warn",
        summary: "Revisá los datos del usuario",
      }),
    );
  });

  it("opens the detail with profile and enrollments of a participant", () => {
    setup(admin, []);
    usersService.getUserProfile.and.returnValue(
      of({ user: {}, role_data: { participant_id: "part-1" } }),
    );
    education.getParticipantEnrollments.and.returnValue(
      of([
        {
          id: "e1",
          cursoId: "c1",
          courseTitle: "Panadería",
          estado: "activa",
        } as never,
        { id: "e2", cursoId: "c2", estado: "baja" } as never,
      ]),
    );
    const user = row({
      id: "u1",
      originalUser: apiUser({ user_id: "u1", role_id: "role_participant" }),
    });

    component.openUserDetail(user);

    expect(component.showDetailModal).toBeTrue();
    expect(user.profileData.role_data.participant_id).toBe("part-1");
    expect(education.getParticipantEnrollments).toHaveBeenCalledWith("part-1");
    expect(user.coursesList).toEqual([
      jasmine.objectContaining({
        id: "e1",
        cursoId: "c1",
        courseTitle: "Panadería",
      }),
    ]);
  });

  it("loads the courses of a teacher in the detail", () => {
    setup(admin, []);
    usersService.getUserProfile.and.returnValue(
      throwError(() => new Error("x")),
    );
    education.getTeacherCourses.and.returnValue(of([{ id: "c1" } as never]));
    const user = row({
      id: "t1",
      originalUser: apiUser({ user_id: "t1", role_id: "role_teacher" }),
    });

    component.openUserDetail(user);

    expect(component.showDetailModal).toBeTrue();
    expect(education.getTeacherCourses).toHaveBeenCalledWith("t1");
    expect(user.coursesList?.length).toBe(1);
  });

  it("does not let a volunteer edit non-participants", () => {
    setup({ user: apiUser({ role_id: "role_volunteer" }) }, []);
    const toasts = spyToasts();
    const teacher = row({
      originalUser: apiUser({ user_id: "t1", role_id: "role_teacher" }),
    });

    component.openEditUser(teacher, new Event("click"));

    expect(toasts).toHaveBeenCalledWith(
      jasmine.objectContaining({ severity: "info" }),
    );
    expect(component.showEditModal).toBeFalse();
  });

  it("loads the edit form normalizing the legacy 'accepted' status", () => {
    setup(admin, []);
    usersService.getUserProfile.and.returnValue(
      of({
        user: {},
        role_data: {
          participant_id: "part-1",
          approval_status: "accepted",
          birthdate: "2000-01-01T00:00:00Z",
        },
      }),
    );
    const user = row({
      originalUser: apiUser({
        user_id: "u1",
        first_name: "Ana",
        role_id: "role_participant",
      }),
    });

    component.openEditUser(user, new Event("click"));

    expect(component.showEditModal).toBeTrue();
    expect(component.editForm).toEqual(
      jasmine.objectContaining({
        first_name: "Ana",
        approval_status: "approved",
        birthdate: "2000-01-01",
        participant_id: "part-1",
      }),
    );
  });

  it("closes detail modal and opens edit modal when editing from detail", () => {
    // Arrange
    setup(admin, []);
    usersService.getUserProfile.and.returnValue(
      of({
        user: { user_id: "u1", first_name: "Ana", role_id: "role_participant" },
        role_data: { participant_id: "part-1" },
      }),
    );
    const user = row({
      originalUser: apiUser({
        user_id: "u1",
        first_name: "Ana",
        role_id: "role_participant",
      }),
    });
    component.selectedUser = user;
    component.showDetailModal = true;
    fixture.detectChanges();

    // Act
    const editBtn = fixture.nativeElement.querySelector(
      'p-dialog button.btn-save[aria-label="Editar a ' + user.name + '"]',
    ) as HTMLButtonElement | null;
    expect(editBtn).not.toBeNull();
    editBtn?.click();

    // Assert
    expect(component.showDetailModal).toBeFalse();
    expect(component.showEditModal).toBeTrue();
  });

  it("saves the user and its role data, recording who approved it", () => {
    setup(admin, []);
    usersService.updateUser.and.returnValue(of({}));
    usersService.updateRoleData.and.returnValue(of({}));
    component.selectedUser = row({
      originalUser: apiUser({ user_id: "u1", role_id: "role_participant" }),
    });
    component.editForm = {
      first_name: "Ana",
      last_name: "P",
      phone: "1",
      status: "active",
      participant_id: "part-1",
      approval_status: "approved",
      birthdate: "2000-01-01",
    };
    component.showEditModal = true;

    component.saveEdit();

    expect(usersService.updateUser).toHaveBeenCalledWith("u1", {
      first_name: "Ana",
      last_name: "P",
      phone: "1",
      status: "active",
    });
    const [table, id, payload] =
      usersService.updateRoleData.calls.mostRecent().args;
    expect(table).toBe("participants");
    expect(id).toBe("part-1");
    expect(payload).toEqual(
      jasmine.objectContaining({
        approval_status: "approved",
        approved_by: "admin-1",
      }),
    );
    expect(payload.first_name).toBeUndefined();
    expect(component.showEditModal).toBeFalse();
  });

  it("skips the role update for admins and for users without a role profile", () => {
    setup(admin, []);
    usersService.updateUser.and.returnValue(of({}));

    component.selectedUser = row({
      originalUser: apiUser({ user_id: "a1", role_id: "role_admin" }),
    });
    component.editForm = { first_name: "A" };
    component.saveEdit();

    component.selectedUser = row({
      originalUser: apiUser({ user_id: "v1", role_id: "role_volunteer" }),
    });
    component.editForm = { first_name: "V" }; // sin volunteer_id: no existe el perfil
    component.saveEdit();

    expect(usersService.updateUser).toHaveBeenCalledTimes(2);
    expect(usersService.updateRoleData).not.toHaveBeenCalled();
  });

  it("shows an error toast when saving fails", () => {
    setup(admin, []);
    const toasts = spyToasts();
    usersService.updateUser.and.returnValue(throwError(() => new Error("403")));
    component.selectedUser = row({ originalUser: apiUser({ user_id: "u1" }) });

    component.saveEdit();

    expect(toasts).toHaveBeenCalledWith(
      jasmine.objectContaining({ severity: "error", detail: "403" }),
    );
  });

  describe("eliminar usuario", () => {
    const ana = () =>
      row({ name: "Ana", originalUser: apiUser({ user_id: "u9" }) });

    it("pide confirmación, borra, avisa y recarga la lista", () => {
      setup(admin, []);
      const toasts = spyToasts();
      const confirm = autoConfirm();
      usersService.deleteUser.and.returnValue(of(undefined));

      component.deleteUser(ana(), new Event("click"));

      expect(confirm).toHaveBeenCalledWith(
        jasmine.objectContaining({ header: "Eliminar usuario" }),
      );
      expect(usersService.deleteUser).toHaveBeenCalledWith("u9");
      expect(toasts).toHaveBeenCalledWith(
        jasmine.objectContaining({ severity: "success" }),
      );
      expect(usersService.listUsers).toHaveBeenCalledTimes(2);
    });

    it("no borra si se cancela la confirmación", () => {
      setup(admin, []);
      const confirm = fixture.debugElement.injector.get(ConfirmationService);
      spyOn(confirm, "confirm").and.returnValue(confirm);

      component.deleteUser(ana(), new Event("click"));

      expect(usersService.deleteUser).not.toHaveBeenCalled();
    });

    it("muestra el error del backend si no se pudo borrar", () => {
      setup(admin, []);
      const toasts = spyToasts();
      autoConfirm();
      usersService.deleteUser.and.returnValue(
        throwError(() => new Error("forbidden")),
      );

      component.deleteUser(ana(), new Event("click"));

      expect(toasts).toHaveBeenCalledWith(
        jasmine.objectContaining({ severity: "error", detail: "forbidden" }),
      );
      expect(usersService.listUsers).toHaveBeenCalledTimes(1);
    });

    it("avisa que se perderán los documentos al eliminar un participante", () => {
      setup(admin, []);
      const confirm = autoConfirm();
      usersService.deleteUser.and.returnValue(of(undefined));
      const participantRow = row({
        name: "Ana",
        originalUser: apiUser({ user_id: "u9", role_id: "role_participant" }),
      });

      component.deleteUser(participantRow, new Event("click"));

      expect(confirm).toHaveBeenCalledWith(
        jasmine.objectContaining({
          header: "Eliminar usuario",
          message: jasmine.stringMatching(/documentos adjuntos/i),
        }),
      );
    });

    it("ignora filas sin id de usuario", () => {
      setup(admin, []);
      const confirm = autoConfirm();
      component.deleteUser(row({}), new Event("click"));
      expect(confirm).not.toHaveBeenCalled();
    });
  });

  it("checks canEditPicture correctly for staff and participants", () => {
    setup(admin, []);
    component.currentUserRoleId = "role_admin";
    component.selectedUser = row({
      role: "Participante",
      originalUser: apiUser({ user_id: "p1", role_id: "role_participant" }),
    });
    expect(component.canEditPicture()).toBeTrue();

    component.selectedUser = row({
      role: "Docente",
      originalUser: apiUser({ user_id: "t1", role_id: "role_teacher" }),
    });
    expect(component.canEditPicture()).toBeFalse();
  });

  it("uploads and synchronizes participant detail picture", () => {
    setup(admin, []);
    usersService.updateRoleData.and.returnValue(of({}));
    const fakeResume = {
      data: { basics: { picture: "https://gcp.bucket/pictures/p1/pic.jpg" } },
    } as any;
    rxResumeService.uploadUserPictureByAdmin.and.returnValue(of(fakeResume));

    const participantRow = row({
      id: "p1",
      role: "Participante",
      originalUser: apiUser({ user_id: "p1", role_id: "role_participant" }),
      profileData: { role_data: { participant_id: "part-1", image_url: "" } },
    });
    component.users = [participantRow];
    component.selectedUser = participantRow;

    const file = new File(["dummy"], "photo.png", { type: "image/png" });
    const event = { target: { files: [file] } };

    component.onDetailPictureSelected(event);

    expect(rxResumeService.uploadUserPictureByAdmin).toHaveBeenCalledWith(
      "p1",
      file,
    );
    expect(component.selectedUser.image_url).toBe(
      "https://gcp.bucket/pictures/p1/pic.jpg",
    );
    expect(usersService.updateRoleData).toHaveBeenCalledWith(
      "participants",
      "part-1",
      {
        image_url: "https://gcp.bucket/pictures/p1/pic.jpg",
      },
    );
  });

  it("uploads a document for a participant", () => {
    setup(admin, []);
    const participantRow = row({
      id: "p1",
      role: "Participante",
      originalUser: apiUser({ user_id: "p1", role_id: "role_participant" }),
      profileData: { role_data: { participant_id: "part-1" } },
    });
    component.selectedUser = participantRow;
    component.participantDocuments = [];

    const file = new File(["dummy"], "dni.pdf", { type: "application/pdf" });
    const event = { target: { files: [file], value: "C:\\fakepath\\dni.pdf" } };

    component.onDocumentSelected(event);

    expect(usersService.uploadParticipantDocument).toHaveBeenCalledWith(
      "part-1",
      file,
      "dni.pdf",
    );
    expect(component.participantDocuments).toHaveSize(1);
    expect(component.participantDocuments[0].id).toBe("pdoc-1");
  });

  it("manages document edit state and updates document", () => {
    setup(admin, []);
    const participantRow = row({
      id: "p1",
      role: "Participante",
      originalUser: apiUser({ user_id: "p1", role_id: "role_participant" }),
      profileData: { role_data: { participant_id: "part-1" } },
    });
    component.selectedUser = participantRow;
    component.participantDocuments = [{ id: "pdoc-1", name: "doc1.pdf" }];

    component.startEditDocument(component.participantDocuments[0]);
    expect(component.editingDocId).toBe("pdoc-1");
    expect(component.editingDocName).toBe("doc1.pdf");

    component.editingDocName = "doc1_edit.pdf";
    const replaceFile = new File(["updated"], "doc1_new.pdf", {
      type: "application/pdf",
    });
    component.onEditDocFileSelected({ target: { files: [replaceFile] } });

    component.saveEditDocument("pdoc-1");

    expect(usersService.updateParticipantDocument).toHaveBeenCalledWith(
      "part-1",
      "pdoc-1",
      replaceFile,
      "doc1_edit.pdf",
    );
    expect(component.participantDocuments[0].name).toBe("doc1_edit.pdf");
    expect(component.editingDocId).toBeNull();
  });

  it("deletes a document for a participant", () => {
    setup(admin, []);
    spyOn(window, "confirm").and.returnValue(true);
    const participantRow = row({
      id: "p1",
      role: "Participante",
      originalUser: apiUser({ user_id: "p1", role_id: "role_participant" }),
      profileData: { role_data: { participant_id: "part-1" } },
    });
    component.selectedUser = participantRow;
    component.participantDocuments = [
      { id: "pdoc-1", name: "doc1.pdf" },
      { id: "pdoc-2", name: "doc2.pdf" },
    ];

    component.deleteDocument("pdoc-1");

    expect(usersService.deleteParticipantDocument).toHaveBeenCalledWith(
      "part-1",
      "pdoc-1",
    );
    expect(component.participantDocuments).toHaveSize(1);
    expect(component.participantDocuments[0].id).toBe("pdoc-2");
  });
});

describe("validateNewParticipant (HU-07, HU-01)", () => {
  const ok = {
    role_id: "role_participant",
    email: "ana@gmail.com",
    dni: "30111222",
    address: "Calle 1",
    phone: "351",
  };
  it("acepta un participante completo y no valida otros roles", () => {
    expect(validateNewParticipant(ok)).toBe("");
    expect(
      validateNewParticipant({
        role_id: "role_company",
        email: "x@empresa.com",
      }),
    ).toBe("");
  });
  it("pide Gmail, DNI de 7 u 8 números y dirección", () => {
    expect(validateNewParticipant({ ...ok, email: "a@hotmail.com" })).toContain(
      "Gmail",
    );
    expect(validateNewParticipant({ ...ok, dni: "30.111.222" })).toContain(
      "DNI",
    );
    expect(validateNewParticipant({ ...ok, address: "" })).toContain(
      "dirección",
    );
  });
});

describe("validateNewUserForm & evaluatePasswordRequirements", () => {
  const validBase = {
    first_name: "Ana",
    last_name: "Paz",
    email: "ana@empresa.com",
    phone: "+54 9 351 123-4567",
    password: "Password1!",
    role_id: "role_admin",
  };

  it("accepts a valid non-participant user form", () => {
    // Arrange & Act
    const errors = validateNewUserForm(validBase, ["role_admin"]);

    // Assert
    expect(errors).toEqual({});
  });

  it("rejects invalid name lengths, phone characters, and password complexity", () => {
    // Arrange & Act
    const errors = validateNewUserForm({
      ...validBase,
      first_name: "A".repeat(51),
      last_name: "123",
      phone: "tel-abc",
      password: "password123",
    });

    // Assert
    expect(errors.first_name).toContain("50");
    expect(errors.last_name).toBeDefined();
    expect(errors.phone).toContain("teléfono válido");
    expect(errors.password).toContain("mayúscula");
  });

  it("evaluates all password checklist flags accurately", () => {
    // Arrange & Act
    const weak = evaluatePasswordRequirements("abc");
    const strong = evaluatePasswordRequirements("ClaveSegura1!");

    // Assert
    expect(weak.minLength).toBeFalse();
    expect(weak.hasUpper).toBeFalse();
    expect(weak.hasLower).toBeTrue();
    expect(weak.hasSpecial).toBeFalse();

    expect(strong.minLength).toBeTrue();
    expect(strong.maxLength).toBeTrue();
    expect(strong.hasUpper).toBeTrue();
    expect(strong.hasLower).toBeTrue();
    expect(strong.hasSpecial).toBeTrue();
    expect(strong.noNullByte).toBeTrue();
  });
});

describe("UsuariosComponent.approvalDecision (HU-12)", () => {
  it("solo decide cuando la cuenta estaba pendiente", () => {
    const c = Object.create(UsuariosComponent.prototype) as UsuariosComponent;
    c.originalApprovalStatus = "pending";
    c.editForm = { approval_status: "rejected" };
    expect(c.approvalDecision()).toBe("rejected");
    c.editForm = { approval_status: "approved" };
    expect(c.approvalDecision()).toBe("approved");
    c.originalApprovalStatus = "approved";
    expect(c.approvalDecision()).toBeNull();
  });
});

describe("UsuariosComponent: aprobar desde la lista (HU-12, HU-38)", () => {
  const pendiente = (role: string, role_id: string) =>
    ({
      id: "u1",
      name: "Ana Paz",
      email: "a@gmail.com",
      phone: "",
      role,
      status: "Activo",
      roleApprovalStatus: "pending",
      originalUser: { user_id: "u1", role_id },
    }) as unknown as DashboardUser;

  function crear(voluntario = false) {
    const c = Object.create(UsuariosComponent.prototype) as UsuariosComponent;
    c.users = [
      pendiente("Voluntario", "role_volunteer"),
      pendiente("Participante", "role_participant"),
    ];
    c.isVolunteerOnly = voluntario;
    c.selectedRole = "Todos los roles";
    return c;
  }

  it("el admin ve todas las pendientes; el voluntario solo participantes", () => {
    expect(crear().pendientes).toHaveSize(2);
    expect(crear(true).pendientes).toHaveSize(1);
  });

  it("el filtro deja solo las pendientes", () => {
    const c = crear();
    c.users.push({
      ...pendiente("Docente", "role_teacher"),
      roleApprovalStatus: "approved",
    });
    c.togglePendientes();
    expect(c.filteredUsers).toHaveSize(2);
    c.togglePendientes();
    expect(c.filteredUsers).toHaveSize(3);
  });

  it("aprobar pide confirmación y llama a setApproval", () => {
    const c = crear();
    const usersService = jasmine.createSpyObj("UsersService", ["setApproval"]);
    usersService.setApproval.and.returnValue(of({}));
    const recarga = spyOn(c as any, "loadUsers");
    const confirmation = { confirm: (o: { accept: () => void }) => o.accept() };
    const messages = jasmine.createSpyObj("MessageService", ["add"]);
    Object.assign(c, { usersService, confirmation, messages });
    c.decidirAprobacion(c.users[0], "approved", new Event("click"));
    expect(usersService.setApproval).toHaveBeenCalledWith("u1", "approved");
    expect(messages.add).toHaveBeenCalledWith(
      jasmine.objectContaining({ summary: "Cuenta aprobada" }),
    );
    expect(recarga).toHaveBeenCalled();
  });

  it("rechazar desde la lista confirma la eliminación, llama a setApproval y recarga", () => {
    // Arrange
    const c = crear();
    const usersService = jasmine.createSpyObj("UsersService", ["setApproval"]);
    usersService.setApproval.and.returnValue(of({}));
    const recarga = spyOn(c as any, "loadUsers");
    let confirmOpts: any;
    const confirmation = {
      confirm: (o: any) => {
        confirmOpts = o;
        o.accept();
      },
    };
    const messages = jasmine.createSpyObj("MessageService", ["add"]);
    Object.assign(c, { usersService, confirmation, messages });

    // Act
    c.decidirAprobacion(c.users[0], "rejected", new Event("click"));

    // Assert
    expect(confirmOpts.message).toContain("eliminar");
    expect(usersService.setApproval).toHaveBeenCalledWith("u1", "rejected");
    expect(messages.add).toHaveBeenCalledWith(
      jasmine.objectContaining({
        summary: "Cuenta rechazada",
        detail: jasmine.stringMatching(/eliminada/),
      }),
    );
    expect(recarga).toHaveBeenCalled();
  });

  it("rechazar desde el modal de edición pide confirmación y llama a setApproval sin actualizar el usuario", () => {
    // Arrange
    const c = crear();
    const usersService = jasmine.createSpyObj("UsersService", [
      "setApproval",
      "updateUser",
      "updateRoleData",
    ]);
    usersService.setApproval.and.returnValue(of({}));
    const recarga = spyOn(c as any, "loadUsers");
    const confirmation = { confirm: (o: { accept: () => void }) => o.accept() };
    const messages = jasmine.createSpyObj("MessageService", ["add"]);
    Object.assign(c, { usersService, confirmation, messages });
    c.selectedUser = c.users[0];
    c.originalApprovalStatus = "pending";
    c.editForm = { approval_status: "rejected" };
    c.showEditModal = true;

    // Act
    c.saveEdit();

    // Assert
    expect(usersService.updateUser).not.toHaveBeenCalled();
    expect(usersService.updateRoleData).not.toHaveBeenCalled();
    expect(usersService.setApproval).toHaveBeenCalledWith("u1", "rejected");
    expect(c.showEditModal).toBeFalse();
    expect(recarga).toHaveBeenCalled();
  });
});

describe("UsuariosComponent (descarga de informe de datos personales)", () => {
  let component: UsuariosComponent;
  let fixture: ComponentFixture<UsuariosComponent>;
  let authService: jasmine.SpyObj<AuthService>;
  let usersService: jasmine.SpyObj<UsersService>;
  let education: jasmine.SpyObj<EducationService>;
  let contenidosService: jasmine.SpyObj<ContenidosService>;
  let jobOfferService: jasmine.SpyObj<JobOfferService>;
  let rxResumeService: jasmine.SpyObj<RxResumeService>;
  let userDataReportService: jasmine.SpyObj<UserDataReportService>;

  function init(roleId: string, users: User[] = []) {
    authService = jasmine.createSpyObj<AuthService>("AuthService", [
      "isAuthenticated",
    ]);
    usersService = jasmine.createSpyObj<UsersService>("UsersService", [
      "listUsers",
      "getUserProfile",
      "getParticipantDocuments",
    ]);
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "getParticipantEnrollments",
      "getTeacherCourses",
      "getParticipantPersonalAttendance",
    ]);
    education.getParticipantPersonalAttendance.and.returnValue(
      of({
        participanteId: "part-1",
        resumenCentro: { total: 0, presentes: 0, ausentes: 0, porcentaje: 0 },
        asistenciaCentro: [],
        resumenCursos: {
          cursosTotal: 0,
          actividadesTotal: 0,
          actividadesEntregadas: 0,
          porcentaje: 0,
        },
        cursos: [],
      }),
    );
    rxResumeService = jasmine.createSpyObj<RxResumeService>("RxResumeService", [
      "getUserResumeByAdmin",
      "uploadUserPictureByAdmin",
    ]);
    userDataReportService = jasmine.createSpyObj<UserDataReportService>(
      "UserDataReportService",
      ["exportUserDataByStaff"],
    );

    authService.isAuthenticated.and.returnValue(
      of({
        user: apiUser({ user_id: "actor-1", role_id: roleId }),
        role_id: roleId,
      }),
    );
    usersService.listUsers.and.returnValue(of(users));
    usersService.getParticipantDocuments.and.returnValue(of([]));
    education.getParticipantEnrollments.and.returnValue(of([]));
    education.getTeacherCourses.and.returnValue(of([]));
    contenidosService = jasmine.createSpyObj<ContenidosService>(
      "ContenidosService",
      ["listar"],
    );
    contenidosService.listar.and.returnValue(of([]));
    jobOfferService = jasmine.createSpyObj<JobOfferService>("JobOfferService", [
      "getOffers",
    ]);
    jobOfferService.getOffers.and.returnValue(of([]));
    rxResumeService.getUserResumeByAdmin.and.returnValue(of(null as any));
    userDataReportService.exportUserDataByStaff.and.resolveTo();

    TestBed.configureTestingModule({
      imports: [UsuariosComponent, NoopAnimationsModule],
      providers: [
        { provide: AuthService, useValue: authService },
        { provide: UsersService, useValue: usersService },
        { provide: EducationService, useValue: education },
        { provide: ContenidosService, useValue: contenidosService },
        { provide: JobOfferService, useValue: jobOfferService },
        { provide: RxResumeService, useValue: rxResumeService },
        { provide: UserDataReportService, useValue: userDataReportService },
      ],
    });
    fixture = TestBed.createComponent(UsuariosComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  }

  it("allows role_admin to export data for all roles", () => {
    // Arrange
    init("role_admin");
    const roles = [
      { role: "Participante", role_id: "role_participant" },
      { role: "Docente", role_id: "role_teacher" },
      { role: "Voluntario", role_id: "role_volunteer" },
      { role: "Empresa", role_id: "role_company" },
      { role: "Responsable", role_id: "role_admin" },
    ];

    // Act & Assert
    for (const r of roles) {
      const target = row({
        id: r.role_id,
        role: r.role,
        originalUser: apiUser({ user_id: r.role_id, role_id: r.role_id }),
      });
      expect(component.canExportUserData(target)).toBeTrue();
    }
  });

  it("restricts role_volunteer to exporting only role_participant data", () => {
    // Arrange
    init("role_volunteer");
    const participant = row({
      id: "p-1",
      role: "Participante",
      originalUser: apiUser({ user_id: "p-1", role_id: "role_participant" }),
    });
    const teacher = row({
      id: "t-1",
      role: "Docente",
      originalUser: apiUser({ user_id: "t-1", role_id: "role_teacher" }),
    });
    const adminUser = row({
      id: "a-1",
      role: "Responsable",
      originalUser: apiUser({ user_id: "a-1", role_id: "role_admin" }),
    });

    // Act & Assert
    expect(component.canExportUserData(participant)).toBeTrue();
    expect(component.canExportUserData(teacher)).toBeFalse();
    expect(component.canExportUserData(adminUser)).toBeFalse();
  });

  it("renders download button next to CV buttons for participants and alone for admin without role_data", () => {
    // Arrange
    init("role_admin");

    // Act: participant
    component.selectedUser = row({
      id: "p-1",
      name: "Ana",
      role: "Participante",
      originalUser: apiUser({ user_id: "p-1", role_id: "role_participant" }),
      profileData: {
        user: { user_id: "p-1", role_id: "role_participant" },
        role_data: { participant_id: "part-1" },
      },
    });
    component.showDetailModal = true;
    fixture.detectChanges();
    const participantActions = fixture.nativeElement.querySelector(
      ".detail-role-actions",
    ) as HTMLElement;

    // Assert: participant
    expect(participantActions.textContent).toContain("Ver CV público");
    expect(participantActions.textContent).toContain("Editar CV");
    expect(participantActions.textContent).toContain(
      "Descargar informe en PDF",
    );
    expect(participantActions.textContent).toContain("Asistencias personales");

    // Act: admin without role_data
    component.selectedUser = row({
      id: "a-1",
      name: "Boss",
      role: "Responsable",
      originalUser: apiUser({ user_id: "a-1", role_id: "role_admin" }),
      profileData: { user: { user_id: "a-1", role_id: "role_admin" } },
    });
    fixture.detectChanges();
    const adminActions = fixture.nativeElement.querySelector(
      ".detail-role-actions",
    ) as HTMLElement;

    // Assert: admin
    expect(adminActions.textContent).not.toContain("Ver CV público");
    expect(adminActions.textContent).not.toContain("Editar CV");
    expect(adminActions.textContent).not.toContain("Asistencias personales");
    expect(adminActions.textContent).toContain("Descargar informe en PDF");
  });

  it("opens personal attendance modal resolving participant_id from profile", async () => {
    // Arrange
    init("role_volunteer");
    const target = row({
      id: "u-p1",
      name: "Ana Paz",
      role: "Participante",
      originalUser: apiUser({ user_id: "u-p1", role_id: "role_participant" }),
    });
    usersService.getUserProfile.and.returnValue(
      of({
        user: apiUser({ user_id: "u-p1", role_id: "role_participant" }),
        role_data: { participant_id: "part-99" },
      }),
    );

    // Act
    await component.openPersonalAttendance(target);

    // Assert
    expect(component.showPersonalAttendanceModal).toBeTrue();
    expect(component.attendanceParticipantId).toBe("part-99");
    expect(component.attendanceParticipantName).toBe("Ana Paz");
  });

  it("exports selected user data and shows success toast", async () => {
    // Arrange
    init("role_admin");
    const toastSpy = spyOn(
      fixture.debugElement.injector.get(MessageService),
      "add",
    );
    const profile = {
      user: apiUser({ user_id: "p-1", role_id: "role_participant" }),
      role_data: { participant_id: "part-1" },
    };
    usersService.getUserProfile.and.returnValue(of(profile));
    usersService.getParticipantDocuments.and.returnValue(
      of([{ id: "d-1", name: "DNI.pdf" }]),
    );
    component.selectedUser = row({
      id: "p-1",
      name: "Ana Pérez",
      role: "Participante",
      originalUser: apiUser({ user_id: "p-1", role_id: "role_participant" }),
    });
    component.participantDocuments = [];

    // Act
    await component.exportSelectedUserData();

    // Assert
    expect(usersService.getUserProfile).toHaveBeenCalledWith("p-1");
    expect(usersService.getParticipantDocuments).toHaveBeenCalledWith("part-1");
    expect(userDataReportService.exportUserDataByStaff).toHaveBeenCalledWith(
      profile,
      [{ id: "d-1", name: "DNI.pdf" }],
    );
    expect(component.isExportingUserData).toBeFalse();
    expect(toastSpy).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "success",
        summary: "Informe generado",
      }),
    );
  });

  it("shows error toast when report export fails", async () => {
    // Arrange
    init("role_admin");
    spyOn(console, "error");
    const toastSpy = spyOn(
      fixture.debugElement.injector.get(MessageService),
      "add",
    );
    userDataReportService.exportUserDataByStaff.and.rejectWith(
      new Error("fallo pdf"),
    );
    component.selectedUser = row({
      id: "t-1",
      name: "Juan",
      role: "Docente",
      originalUser: apiUser({ user_id: "t-1", role_id: "role_teacher" }),
      profileData: { user: { user_id: "t-1", role_id: "role_teacher" } },
    });

    // Act
    await component.exportSelectedUserData();

    // Assert
    expect(component.isExportingUserData).toBeFalse();
    expect(toastSpy).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "error",
        summary: "No se pudo generar el informe",
        detail: "fallo pdf",
      }),
    );
  });

  it("shows associated courses only for participants and internal teachers", () => {
    // Arrange
    init("role_admin");
    const participant = row({
      originalUser: apiUser({ user_id: "p1", role_id: "role_participant" }),
    });
    const internalTeacher = row({
      originalUser: apiUser({
        user_id: "t1",
        role_id: "role_teacher",
        role_data: { is_external: false },
      }),
    });
    const externalTeacher = row({
      originalUser: apiUser({
        user_id: "t2",
        role_id: "role_teacher",
        role_data: { is_external: true },
      }),
    });
    const volunteer = row({
      originalUser: apiUser({ user_id: "v1", role_id: "role_volunteer" }),
    });
    const company = row({
      originalUser: apiUser({ user_id: "c1", role_id: "role_company" }),
    });
    const adminUser = row({
      originalUser: apiUser({ user_id: "a1", role_id: "role_admin" }),
    });

    // Act & Assert
    expect(component.shouldShowAssociatedCourses(participant)).toBeTrue();
    expect(component.shouldShowAssociatedCourses(internalTeacher)).toBeTrue();
    expect(component.shouldShowAssociatedCourses(externalTeacher)).toBeFalse();
    expect(component.shouldShowAssociatedCourses(volunteer)).toBeFalse();
    expect(component.shouldShowAssociatedCourses(company)).toBeFalse();
    expect(component.shouldShowAssociatedCourses(adminUser)).toBeFalse();
  });

  it("loads uploaded materials instead of courses for external teachers", () => {
    // Arrange
    init("role_admin");
    const externalUser = row({
      id: "t-ext",
      name: "Diego Peralta",
      role: "Docente",
      originalUser: apiUser({ user_id: "t-ext", role_id: "role_teacher" }),
    });
    usersService.getUserProfile.and.returnValue(
      of({
        user: externalUser.originalUser,
        role_data: { is_external: true },
      }),
    );
    contenidosService.listar.and.returnValue(
      of([
        {
          id: "m1",
          docenteId: "t-ext",
          titulo: "Guía de compostaje",
          descripcion: "",
          archivoNombre: "compost.pdf",
          archivoTipo: "application/pdf",
          archivoTamano: 1024,
          estadoModeracion: "aprobado",
          fechaSubida: "2026-04-01T10:00:00Z",
        },
        {
          id: "m2",
          docenteId: "otro-docente",
          titulo: "Otro material",
          descripcion: "",
          archivoNombre: "otro.pdf",
          archivoTipo: "application/pdf",
          archivoTamano: 1024,
          estadoModeracion: "pendiente",
          fechaSubida: "2026-04-02T10:00:00Z",
        },
      ]),
    );

    // Act
    component.openUserDetail(externalUser);

    // Assert
    expect(component.isExternalTeacher(externalUser)).toBeTrue();
    expect(education.getTeacherCourses).not.toHaveBeenCalled();
    expect(contenidosService.listar).toHaveBeenCalled();
    expect(component.externalTeacherMaterials.map((m) => m.id)).toEqual(["m1"]);
  });

  it("excludes the currently logged-in user from the users table", () => {
    // Arrange & Act
    init("role_admin", [
      apiUser({
        user_id: "actor-1",
        first_name: "Mi",
        last_name: "Perfil",
        role_id: "role_admin",
      }),
      apiUser({
        user_id: "u-other",
        first_name: "Otro",
        last_name: "Usuario",
        role_id: "role_volunteer",
      }),
    ]);

    // Assert
    expect(component.filteredUsers.map((u) => u.id)).toEqual(["u-other"]);
  });

  it("loads only active job offers of the selected company in detail modal", () => {
    // Arrange
    init("role_admin");
    const companyUser = row({
      id: "comp-user-1",
      name: "Solares SA",
      role: "Empresa",
      originalUser: apiUser({
        user_id: "comp-user-1",
        role_id: "role_company",
      }),
    });
    usersService.getUserProfile.and.returnValue(
      of({
        user: companyUser.originalUser,
        role_data: { business_name: "Solares SA", cuit: "30-71234567-8" },
      }),
    );
    jobOfferService.getOffers.and.returnValue(
      of([
        {
          id: "of-activa",
          empresa_id: "comp-user-1",
          titulo: "Asistente Junior",
          descripcion: "",
          ubicacion: "Córdoba",
          modalidad: "Presencial",
          tipo_empleo: "Tiempo completo",
          salario: "A convenir",
          horario: "9 a 17",
          requisitos: [],
          estado: "Activa",
        },
        {
          id: "of-pendiente",
          empresa_id: "comp-user-1",
          titulo: "Soporte",
          descripcion: "",
          ubicacion: "Córdoba",
          modalidad: "Presencial",
          tipo_empleo: "Medio tiempo",
          salario: "A convenir",
          horario: "9 a 13",
          requisitos: [],
          estado: "Pendiente",
        },
        {
          id: "of-otra-empresa",
          empresa_id: "otra-comp",
          titulo: "Otro puesto",
          descripcion: "",
          ubicacion: "Córdoba",
          modalidad: "Virtual",
          tipo_empleo: "Tiempo completo",
          salario: "A convenir",
          horario: "9 a 17",
          requisitos: [],
          estado: "Activa",
        },
      ]),
    );

    // Act
    component.openUserDetail(companyUser);

    // Assert
    expect(component.isCompanyUser(companyUser)).toBeTrue();
    expect(jobOfferService.getOffers).toHaveBeenCalled();
    expect(component.companyActiveOffers.map((o) => o.id)).toEqual([
      "of-activa",
    ]);
  });

  it("navigates to course, external material, and job offer views from detail modal", () => {
    // Arrange
    init("role_admin");
    const router = TestBed.inject(Router);
    const navSpy = spyOn(router, "navigate").and.resolveTo(true);
    component.showDetailModal = true;

    // Act & Assert: course
    component.navigateToCourse({ cursoId: "curso-web-1" });
    expect(component.showDetailModal).toBeFalse();
    expect(navSpy).toHaveBeenCalledWith(["/dashboard/cursos", "curso-web-1"]);

    // Act & Assert: external material
    component.showDetailModal = true;
    component.navigateToExternalMaterial({
      id: "m1",
      docenteId: "t-ext",
      titulo: "Guía",
      descripcion: "",
      archivoNombre: "guia.pdf",
      archivoTipo: "application/pdf",
      archivoTamano: 100,
      estadoModeracion: "aprobado",
      fechaSubida: "2026-04-01T10:00:00Z",
    });
    expect(component.showDetailModal).toBeFalse();
    expect(navSpy).toHaveBeenCalledWith(["/dashboard/contenido-docente"], {
      queryParams: { estado: "aprobado" },
    });

    // Act & Assert: active job offer
    component.showDetailModal = true;
    component.navigateToJobOffer({
      id: "of-1",
      empresa_id: "comp-1",
      titulo: "Asistente Junior",
      descripcion: "",
      ubicacion: "Córdoba",
      modalidad: "Híbrida",
      tipo_empleo: "Tiempo completo",
      salario: "A convenir",
      horario: "9 a 17",
      requisitos: [],
      estado: "Activa",
    });
    expect(component.showDetailModal).toBeFalse();
    expect(navSpy).toHaveBeenCalledWith(["/dashboard/ofertas"], {
      queryParams: { estado: "Activa", q: "Asistente Junior" },
    });
  });
});
