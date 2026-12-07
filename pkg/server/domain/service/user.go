/*
Copyright 2022 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/oam-dev/kubevela/pkg/multicluster"

	"golang.org/x/crypto/bcrypt"
	"helm.sh/helm/v3/pkg/time"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	pkgUtils "github.com/oam-dev/kubevela/pkg/utils"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/repository"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// UserService User manage api
type UserService interface {
	AdminConfigured(ctx context.Context) (apisv1.AdminConfiguredResponse, error)
	InitAdmin(ctx context.Context, req apisv1.InitAdminRequest) (apisv1.InitAdminResponse, error)
	GetFirstAdmin(ctx context.Context) (*model.User, error)
	GetUser(ctx context.Context, username string) (*model.User, error)
	DetailUser(ctx context.Context, user *model.User) (*apisv1.DetailUserResponse, error)
	DeleteUser(ctx context.Context, username string) error
	CreateUser(ctx context.Context, req apisv1.CreateUserRequest) (*apisv1.UserBase, error)
	UpdateUser(ctx context.Context, user *model.User, req apisv1.UpdateUserRequest) (*apisv1.UserBase, error)
	ListUsers(ctx context.Context, page, pageSize int, listOptions apisv1.ListUserOptions) (*apisv1.ListUserResponse, error)
	DisableUser(ctx context.Context, user *model.User) error
	EnableUser(ctx context.Context, user *model.User) error
	DetailLoginUserInfo(ctx context.Context) (*apisv1.LoginUserInfoResponse, error)
	UpdateUserLoginTime(ctx context.Context, user *model.User) error
	// GetOrCreateActingUser is the user a service key acts as, created with no
	// roles the first time, so it sees nothing until an admin grants it access.
	GetOrCreateActingUser(ctx context.Context, username string) (*model.User, error)
}

type userServiceImpl struct {
	Store          datastore.DataStore `inject:"datastore"`
	K8sClient      client.Client       `inject:"kubeClient"`
	ProjectService ProjectService      `inject:""`
	RbacService    RBACService         `inject:""`
	SysService     SystemInfoService   `inject:""`
	TargetService  TargetService       `inject:""`
	EnvService     EnvService          `inject:""`
	// Portal is set when this VelaUX is a portal, where projects live on the hubs.
	Portal bool
	// Identity holds the sign-ins a portal keeps to prove who users are to hubs.
	Identity PortalIdentityService `inject:""`
	// initAdminSecret is the namespace/name of a Secret the first admin is
	// made from at start-up, instead of by the first visitor.
	initAdminSecret string
	// login is the sign-in the install sets; with SSO the first admin comes
	// from the identity provider.
	login string
}

// NewUserService new User service
func NewUserService(initAdminSecret, login string) UserService {
	return &userServiceImpl{initAdminSecret: initAdminSecret, login: login}
}

// Init makes the first admin from the init admin Secret, when there is one
// and no user yet. A Secret that cannot be read or used is logged, and VelaUX
// starts with no admin rather than offering the account to the first visitor.
func (u *userServiceImpl) Init(ctx context.Context) error {
	if u.initAdminSecret == "" {
		return nil
	}
	users, err := u.Store.List(ctx, &model.User{}, nil)
	if err != nil || people(users) > 0 {
		return err
	}
	req, err := u.readInitAdminSecret(ctx)
	if err == nil {
		err = u.makeFirstAdmin(ctx, req)
	}
	if err != nil {
		klog.Errorf("the first admin is not made from the Secret %s, and no one can set one up until it is fixed and VelaUX restarted: %v", u.initAdminSecret, err)
	}
	return nil
}

// readInitAdminSecret is the first admin the init admin Secret describes,
// in its keys username, password and email.
func (u *userServiceImpl) readInitAdminSecret(ctx context.Context) (apisv1.InitAdminRequest, error) {
	ns, name, ok := strings.Cut(u.initAdminSecret, "/")
	if !ok {
		return apisv1.InitAdminRequest{}, fmt.Errorf("%q is not namespace/name", u.initAdminSecret)
	}
	secret := &corev1.Secret{}
	if err := u.K8sClient.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, secret); err != nil {
		return apisv1.InitAdminRequest{}, err
	}
	req := apisv1.InitAdminRequest{Name: string(secret.Data["username"]), Password: string(secret.Data["password"]), Email: string(secret.Data["email"])}
	switch {
	case !utils.IsValidName(req.Name):
		return req, fmt.Errorf("username %q is not a valid user name", req.Name)
	case !utils.IsValidPassword(req.Password):
		return req, fmt.Errorf("password must be 8 to 16 characters with a letter and a number")
	case !utils.IsValidEmail(req.Email):
		return req, fmt.Errorf("email %q is not a valid address", req.Email)
	}
	return req, nil
}

// people counts the users who could be the first admin: not service
// accounts, made by the install or a portal before any person, and not those
// a hub made with no roles when they came through its portal until they are
// given one.
func people(users []datastore.Entity) int {
	n := 0
	for _, e := range users {
		if u := e.(*model.User); !u.Service && (!u.ViaPortal || len(u.UserRoles) > 0) {
			n++
		}
	}
	return n
}

// AdminConfigured check if admin user is initialized
func (u *userServiceImpl) AdminConfigured(ctx context.Context) (apisv1.AdminConfiguredResponse, error) {
	users, err := u.Store.List(ctx, &model.User{}, nil)
	if err != nil {
		return apisv1.AdminConfiguredResponse{Configured: true}, err
	}
	// With an init admin Secret or an SSO install, the first admin only ever
	// comes from the Secret or the identity provider.
	ssoInstall := u.login == LoginDex || u.login == LoginSSOOnly
	if people(users) == 0 && u.initAdminSecret == "" && !ssoInstall {
		return apisv1.AdminConfiguredResponse{Configured: false}, nil
	}
	return apisv1.AdminConfiguredResponse{Configured: true}, nil
}

// InitAdmin initialize admin user
func (u *userServiceImpl) InitAdmin(ctx context.Context, req apisv1.InitAdminRequest) (apisv1.InitAdminResponse, error) {
	preCheck, err := u.AdminConfigured(ctx)
	if err != nil {
		return apisv1.InitAdminResponse{}, err
	}
	if preCheck.Configured {
		return apisv1.InitAdminResponse{}, bcode.ErrAdminAlreadyConfigured
	}
	if err := u.makeFirstAdmin(ctx, req); err != nil {
		return apisv1.InitAdminResponse{}, err
	}
	return apisv1.InitAdminResponse{Success: true}, nil
}

// makeFirstAdmin makes the admin user, and the default project, target and
// env they own.
func (u *userServiceImpl) makeFirstAdmin(ctx context.Context, req apisv1.InitAdminRequest) error {
	createUserRequest := apisv1.CreateUserRequest{
		Name:     req.Name,
		Password: req.Password,
		Email:    req.Email,
		Roles:    []string{AdminRole},
		Alias:    model.DefaultAdminUserAlias,
	}
	if _, err := u.CreateUser(ctx, createUserRequest); err != nil {
		return err
	}
	klog.Info("first admin user initialized")
	return u.InitDefaultProjectEnvTarget(ctx, model.DefaultInitNamespace, req.Name)
}

// InitDefaultProjectEnvTarget gives adminUser the default project, target and
// env. A portal has none: projects live on its hubs.
func (u *userServiceImpl) InitDefaultProjectEnvTarget(ctx context.Context, defaultNamespace string, adminUser string) error {
	if u.Portal {
		return nil
	}
	var project = model.Project{}
	entities, err := u.Store.List(ctx, &project, &datastore.ListOptions{FilterOptions: datastore.FilterOptions{}})
	if err != nil {
		return fmt.Errorf("initialize project failed %w", err)
	}
	if len(entities) > 0 {
		for _, project := range entities {
			pro := project.(*model.Project)
			pro.Owner = adminUser
			if err := u.Store.Put(ctx, pro); err != nil {
				return err
			}
			if err := u.RbacService.SyncDefaultRoleAndUsersForProject(ctx, pro); err != nil {
				return fmt.Errorf("fail to sync the default role and users for the project %s %w", pro.Name, err)
			}
		}
		return nil
	}

	count, _ := u.Store.Count(ctx, &project, nil)
	if count > 0 {
		return nil
	}
	klog.Info("no default project found, adding a default project with default env and target")

	_, err = u.ProjectService.CreateProject(ctx, apisv1.CreateProjectRequest{
		Name:        model.DefaultInitName,
		Alias:       "Default",
		Description: model.DefaultProjectDescription,
		Owner:       adminUser,
	})
	if err != nil {
		return fmt.Errorf("initialize project failed %w", err)
	}

	// initialize default target first
	_, err = u.TargetService.CreateTarget(ctx, apisv1.CreateTargetRequest{
		Name:        model.DefaultInitName,
		Alias:       "Default",
		Description: model.DefaultTargetDescription,
		Project:     model.DefaultInitName,
		Cluster: &apisv1.ClusterTarget{
			ClusterName: multicluster.ClusterLocalName,
			Namespace:   defaultNamespace,
		},
	})

	// for idempotence, ignore default target already exist error
	if err != nil && errors.Is(err, bcode.ErrTargetExist) {
		return fmt.Errorf("initialize default target failed %w", err)
	}

	// initialize default target first
	_, err = u.EnvService.CreateEnv(ctx, apisv1.CreateEnvRequest{
		Name:        model.DefaultInitName,
		Alias:       "Default",
		Description: model.DefaultEnvDescription,
		Project:     model.DefaultInitName,
		Namespace:   defaultNamespace,
		Targets:     []string{model.DefaultInitName},
	})
	// for idempotence, ignore default env already exist error
	if err != nil && errors.Is(err, bcode.ErrEnvAlreadyExists) {
		return fmt.Errorf("initialize default environment failed %w", err)
	}
	return nil
}

func (u *userServiceImpl) GetFirstAdmin(ctx context.Context) (*model.User, error) {
	users, err := u.Store.List(ctx, &model.User{}, &datastore.ListOptions{FilterOptions: datastore.FilterOptions{}})
	if err != nil {
		return nil, err
	}
	for _, user := range users {
		if modelUser := user.(*model.User); modelUser != nil && modelUser.IsAdmin() {
			return modelUser, nil
		}
	}
	return nil, bcode.ErrNoAdminUser
}

// GetUser get user
func (u *userServiceImpl) GetUser(ctx context.Context, username string) (*model.User, error) {
	user := &model.User{
		Name: username,
	}
	if err := u.Store.Get(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// DetailUser return user detail
func (u *userServiceImpl) DetailUser(ctx context.Context, user *model.User) (*apisv1.DetailUserResponse, error) {
	roles, err := u.RbacService.ListRole(ctx, "", 0, 0)
	if err != nil {
		klog.Warningf("list platform roles failure %s", err.Error())
	}
	detailUser := convertUserModel(user, roles)
	_, projects, err := u.GenerateUserProjects(ctx, user)
	if err != nil {
		return nil, err
	}
	detailUser.Projects = projects
	return detailUser, nil
}

func (u *userServiceImpl) GenerateUserProjects(ctx context.Context, user *model.User) ([]datastore.Entity, []*apisv1.UserProjectBase, error) {
	pUser := &model.ProjectUser{
		Username: user.Name,
	}
	projectUsers, err := u.Store.List(ctx, pUser, &datastore.ListOptions{
		SortBy: []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}},
	})
	if err != nil {
		return nil, nil, err
	}
	var projects []*apisv1.UserProjectBase
	for _, v := range projectUsers {
		pu, ok := v.(*model.ProjectUser)
		if !ok {
			klog.Errorf("failed to convert project user")
			continue
		}
		project, err := u.ProjectService.DetailProject(ctx, pu.ProjectName)
		if err != nil {
			klog.Errorf("failed to delete project(%s) info: %s", pu.ProjectName, err.Error())
			continue
		}
		roles, err := u.RbacService.ListRole(ctx, project.Name, 0, 0)
		if err != nil {
			klog.Errorf("failed to list project(%s) roles: %s", project.Name, err.Error())
			continue
		}

		var roleAlias = make(map[string]string)
		for _, r := range roles.Roles {
			roleAlias[r.Name] = r.Alias
		}
		projects = append(projects, &apisv1.UserProjectBase{
			Name:        project.Name,
			Alias:       project.Alias,
			Owner:       project.Owner,
			Description: project.Description,
			JoinTime:    pu.CreateTime,
			Roles: func() []apisv1.NameAlias {
				var roles []apisv1.NameAlias
				for _, r := range pu.UserRoles {
					roles = append(roles, apisv1.NameAlias{
						Name:  r,
						Alias: roleAlias[r],
					})
				}
				return roles
			}(),
		})
	}
	return projectUsers, projects, nil
}

// DeleteUser delete user
// canSignInAsAdmin is whether user is an enabled admin who can still sign in:
// with password sign-in off, only through SSO.
func canSignInAsAdmin(user *model.User, ssoOnly bool) bool {
	if user.Disabled || !user.IsAdmin() {
		return false
	}
	return !ssoOnly || strings.HasPrefix(user.SignIn, "sso:")
}

// signInAdmins counts the admins who can sign in, by canSignInAsAdmin.
func signInAdmins(ctx context.Context, store datastore.DataStore, ssoOnly bool) (map[string]bool, error) {
	admins, err := repository.ListAdminUsers(ctx, store)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, a := range admins {
		if canSignInAsAdmin(a, ssoOnly) {
			names[a.Name] = true
		}
	}
	return names, nil
}

// keepAnAdmin refuses a change that leaves no admin able to sign in, when
// user is the only one who still can.
func (u *userServiceImpl) keepAnAdmin(ctx context.Context, user *model.User) error {
	info, err := u.SysService.Get(ctx)
	if err != nil {
		return err
	}
	admins, err := signInAdmins(ctx, u.Store, info.SSOOnly)
	if err != nil {
		return err
	}
	if admins[user.Name] && len(admins) == 1 {
		return bcode.ErrLastAdmin
	}
	return nil
}

func (u *userServiceImpl) DeleteUser(ctx context.Context, username string) error {
	user, err := u.GetUser(ctx, username)
	if err != nil {
		return err
	}
	if user.Installed && !user.RetiredByInstall {
		return bcode.ErrUserInstalled
	}
	if err := u.keepAnAdmin(ctx, user); err != nil {
		return err
	}
	pUser := &model.ProjectUser{
		Username: username,
	}

	projectUsers, err := u.Store.List(ctx, pUser, &datastore.ListOptions{})
	if err != nil {
		return err
	}
	for _, v := range projectUsers {
		pu := v.(*model.ProjectUser)
		if err := u.Store.Delete(ctx, pu); err != nil {
			klog.Errorf("failed to delete project user %s: %s", pu.PrimaryKey(), err.Error())
		}
	}
	if err := u.Store.Delete(ctx, &model.User{Name: username}); err != nil {
		klog.Errorf("failed to delete user %s %v", pkgUtils.Sanitize(username), err.Error())
		return err
	}
	if u.Identity != nil {
		return u.Identity.ForgetLogin(ctx, username)
	}
	return nil
}

// CreateUser create user
func (u *userServiceImpl) CreateUser(ctx context.Context, req apisv1.CreateUserRequest) (*apisv1.UserBase, error) {
	sysInfo, err := u.SysService.Get(ctx)
	if err != nil {
		return nil, err
	}
	if req.Service {
		return u.createServiceAccount(ctx, req)
	}
	if sysInfo.LoginType == model.LoginTypeDex {
		return nil, bcode.ErrUserCannotModified
	}
	hash, err := GeneratePasswordHash(req.Password)
	if err != nil {
		return nil, err
	}

	// TODO: validate the roles, they must be platform roles
	limit, err := callLimit(req.CallLimit)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		Name:      req.Name,
		Alias:     req.Alias,
		Email:     req.Email,
		UserRoles: req.Roles,
		Password:  hash,
		Disabled:  false,
		CallLimit: limit,
	}
	if err := u.Store.Add(ctx, user); err != nil {
		return nil, err
	}
	return convertUserBase(user), nil
}

// createServiceAccount makes a service account: no password or email, as it
// never signs in, so it may be made whichever way people sign in.
func (u *userServiceImpl) createServiceAccount(ctx context.Context, req apisv1.CreateUserRequest) (*apisv1.UserBase, error) {
	if req.Password != "" || req.Email != "" {
		return nil, bcode.ErrServiceAccountSignIn
	}
	limit, err := callLimit(req.CallLimit)
	if err != nil {
		return nil, err
	}
	user := &model.User{Name: req.Name, Alias: req.Alias, UserRoles: req.Roles, Service: true, CallLimit: limit}
	if err := u.Store.Add(ctx, user); err != nil {
		return nil, err
	}
	return convertUserBase(user), nil
}

// UpdateUser update user
func (u *userServiceImpl) UpdateUser(ctx context.Context, user *model.User, req apisv1.UpdateUserRequest) (*apisv1.UserBase, error) {
	if user.Service && (req.Password != "" || req.Email != "") {
		return nil, bcode.ErrServiceAccountSignIn
	}
	switch {
	case req.DefaultCallLimit:
		user.CallLimit = nil
	case req.CallLimit != nil:
		limit, err := callLimit(req.CallLimit)
		if err != nil {
			return nil, err
		}
		user.CallLimit = limit
	}
	sysInfo, err := u.SysService.Get(ctx)
	if err != nil {
		return nil, err
	}
	if req.Password != "" && sysInfo.LoginType == model.LoginTypeDex {
		return nil, bcode.ErrUserCannotModified.SetMessage("passwords are managed by Dex in dex login mode")
	}
	if req.Alias != "" {
		user.Alias = req.Alias
	}
	if req.Password != "" {
		hash, err := GeneratePasswordHash(req.Password)
		if err != nil {
			return nil, err
		}
		user.Password = hash
		user.TokenGeneration++
	}
	if req.Email != "" {
		if user.Email != "" {
			return nil, bcode.ErrUnsupportedEmailModification
		}
		user.Email = req.Email
	}

	// TODO: validate the roles, they must be platform roles
	if req.Roles != nil {
		if !slices.Contains(*req.Roles, AdminRole) {
			if err := u.keepAnAdmin(ctx, user); err != nil {
				return nil, err
			}
		}
		if !sameRoles(user.UserRoles, *req.Roles) {
			user.TokenGeneration++
		}
		user.UserRoles = *req.Roles
	}
	if err := u.Store.Put(ctx, user); err != nil {
		return nil, err
	}
	return convertUserBase(user), nil
}

func sameRoles(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// ListUsers list users
func (u *userServiceImpl) ListUsers(ctx context.Context, page, pageSize int, listOptions apisv1.ListUserOptions) (*apisv1.ListUserResponse, error) {
	user := &model.User{}
	var queries []datastore.FuzzyQueryOption
	if listOptions.Name != "" {
		queries = append(queries, datastore.FuzzyQueryOption{Key: keyName, Query: listOptions.Name})
	}
	if listOptions.Email != "" {
		queries = append(queries, datastore.FuzzyQueryOption{Key: "email", Query: listOptions.Email})
	}
	if listOptions.Alias != "" {
		queries = append(queries, datastore.FuzzyQueryOption{Key: "alias", Query: listOptions.Alias})
	}
	fo := datastore.FilterOptions{Queries: queries}

	var userList []*apisv1.DetailUserResponse
	users, err := u.Store.List(ctx, user, &datastore.ListOptions{
		Page:          page,
		PageSize:      pageSize,
		SortBy:        []datastore.SortOption{{Key: keyCreateTime, Order: datastore.SortOrderDescending}},
		FilterOptions: fo,
	})
	if err != nil {
		return nil, err
	}
	roles, err := u.RbacService.ListRole(ctx, "", 0, 0)
	if err != nil {
		klog.Warningf("list platform roles failure %s", err.Error())
	}
	for _, v := range users {
		user, ok := v.(*model.User)
		if ok {
			userList = append(userList, convertUserModel(user, roles))
		}
	}
	count, err := u.Store.Count(ctx, user, &fo)
	if err != nil {
		return nil, err
	}

	return &apisv1.ListUserResponse{
		Users: userList,
		Total: count,
	}, nil
}

// DisableUser disable user
func (u *userServiceImpl) DisableUser(ctx context.Context, user *model.User) error {
	if user.Disabled {
		return bcode.ErrUserAlreadyDisabled
	}
	if err := u.keepAnAdmin(ctx, user); err != nil {
		return err
	}
	user.Disabled = true
	user.TokenGeneration++
	return u.Store.Put(ctx, user)
}

// EnableUser disable user
func (u *userServiceImpl) EnableUser(ctx context.Context, user *model.User) error {
	if !user.Disabled {
		return bcode.ErrUserAlreadyEnabled
	}
	user.Disabled = false
	return u.Store.Put(ctx, user)
}

// UpdateUserLoginTime records that user signed in now, the way user.SignIn
// says, on the stored user read again, and leaves user as stored. Only those
// two fields are written, so a sign-in keeps what changed since user was read,
// such as a sign-out raising the token generation. A write that races another,
// as two sessions of one user signing in at once do, is tried again.
func (u *userServiceImpl) UpdateUserLoginTime(ctx context.Context, user *model.User) error {
	signedIn := time.Now().Time
	return retry.OnError(retry.DefaultRetry, apierrors.IsConflict, func() error {
		stored := &model.User{Name: user.Name}
		if err := u.Store.Get(ctx, stored); err != nil {
			return err
		}
		stored.LastLoginTime, stored.SignIn = signedIn, user.SignIn
		if err := u.Store.Put(ctx, stored); err != nil {
			return err
		}
		*user = *stored
		return nil
	})
}

// DetailLoginUserInfo get projects and permission policies of login user
func (u *userServiceImpl) DetailLoginUserInfo(ctx context.Context) (*apisv1.LoginUserInfoResponse, error) {
	userName, ok := ctx.Value(&apisv1.CtxKeyUser).(string)
	if !ok {
		return nil, bcode.ErrUnauthorized
	}
	user, err := u.GetUser(ctx, userName)
	if err != nil {
		klog.Errorf("get login user model failure %s", err.Error())
		return nil, bcode.ErrUnauthorized
	}
	projectModels, userProjects, err := u.GenerateUserProjects(ctx, user)
	if err != nil {
		return nil, err
	}
	var projectPermissions = make(map[string][]apisv1.PermissionBase)
	for _, p := range projectModels {
		project := p.(*model.ProjectUser)
		perms, err := u.RbacService.GetUserPermissions(ctx, user, project.ProjectName, false)
		if err != nil {
			klog.Errorf("list user %s perm policies from project %s failure %s", user.Name, project.ProjectName, err.Error())
			continue
		}
		projectPermissions[project.ProjectName] = func() (list []apisv1.PermissionBase) {
			for _, perm := range perms {
				list = append(list, apisv1.PermissionBase{
					Name:       perm.Name,
					Alias:      perm.Alias,
					Resources:  perm.Resources,
					Actions:    perm.Actions,
					Effect:     perm.Effect,
					CreateTime: perm.CreateTime,
					UpdateTime: perm.UpdateTime,
				})
			}
			return
		}()
	}
	perms, err := u.RbacService.GetUserPermissions(ctx, user, "", true)
	if err != nil {
		klog.Errorf("list user %s  platform perm policies failure %s", user.Name, err.Error())
	}
	var platformPermissions []apisv1.PermissionBase
	for _, perm := range perms {
		platformPermissions = append(platformPermissions, apisv1.PermissionBase{
			Name:       perm.Name,
			Alias:      perm.Alias,
			Resources:  perm.Resources,
			Actions:    perm.Actions,
			Effect:     perm.Effect,
			CreateTime: perm.CreateTime,
			UpdateTime: perm.UpdateTime,
		})
	}

	return &apisv1.LoginUserInfoResponse{
		UserBase:            *convertUserBase(user),
		Projects:            userProjects,
		ProjectPermissions:  projectPermissions,
		PlatformPermissions: platformPermissions,
	}, nil
}

func convertUserModel(user *model.User, roles *apisv1.ListRolesResponse) *apisv1.DetailUserResponse {
	var nameAlias = make(map[string]string)
	if roles != nil {
		for _, role := range roles.Roles {
			nameAlias[role.Name] = role.Alias
		}
	}
	return &apisv1.DetailUserResponse{
		UserBase: *convertUserBase(user),
		Roles: func() (list []apisv1.NameAlias) {
			for _, r := range user.UserRoles {
				list = append(list, apisv1.NameAlias{Name: r, Alias: nameAlias[r]})
			}
			return
		}(),
		Projects: make([]*apisv1.UserProjectBase, 0),
	}
}

// callLimit is req checked, as kept on a user; nil is the server's.
func callLimit(req *apisv1.CallLimit) (*model.CallLimit, error) {
	if req == nil {
		return nil, nil
	}
	if req.PerSecond < 0 || req.Burst < 0 || (req.PerSecond > 0 && req.Burst < 1) {
		return nil, bcode.ErrCallLimitInvalid
	}
	return &model.CallLimit{PerSecond: req.PerSecond, Burst: req.Burst}, nil
}

func convertUserBase(user *model.User) *apisv1.UserBase {
	var limit *apisv1.CallLimit
	if user.CallLimit != nil {
		limit = &apisv1.CallLimit{PerSecond: user.CallLimit.PerSecond, Burst: user.CallLimit.Burst}
	}
	return &apisv1.UserBase{
		CallLimit:     limit,
		Name:          user.Name,
		Alias:         user.Alias,
		Email:         user.Email,
		CreateTime:    user.CreateTime,
		LastLoginTime: user.LastLoginTime,
		Disabled:      user.Disabled,
		Service:       user.Service,
		FromPortal:    user.FromPortal,
		Installed:     user.Installed && !user.RetiredByInstall,
		SignIn:        user.SignIn,
		Provisioned:   user.Provisioned,
		SignInGroups:  user.SignInGroups,
		ScimGroups:    user.ScimGroups,
	}
}

// GeneratePasswordHash generate password hash
func GeneratePasswordHash(s string) (string, error) {
	if s == "" {
		return "", bcode.ErrUserInvalidPassword
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(s), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashed), nil
}

func compareHashWithPassword(hash, password string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return bcode.ErrUserInconsistentPassword
	}
	return err
}

// NewTestUserService create the user service instance for testing
func NewTestUserService(ds datastore.DataStore, c client.Client) UserService {
	return &userServiceImpl{
		Store:          ds,
		K8sClient:      c,
		ProjectService: NewTestProjectService(ds, c),
		RbacService:    &rbacServiceImpl{Store: ds},
		TargetService:  NewTestTargetService(ds, c),
		SysService:     &systemInfoServiceImpl{Store: ds, KubeClient: c},
		EnvService:     NewTestEnvService(ds, c),
	}
}

func (u *userServiceImpl) GetOrCreateActingUser(ctx context.Context, username string) (*model.User, error) {
	user := &model.User{Name: username}
	err := u.Store.Get(ctx, user)
	if err == nil && user.Service {
		return nil, bcode.ErrServiceAccountSignIn
	}
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, datastore.ErrRecordNotExist) {
		return nil, err
	}
	if !validUserName(username) {
		return nil, bcode.ErrActAsName
	}
	user = &model.User{Name: username, UserRoles: []string{}}
	if err := u.Store.Add(ctx, user); err != nil {
		if !errors.Is(err, datastore.ErrRecordExist) {
			return nil, err
		}
		// Made by another call at the same moment, and held to the same rule.
		if err := u.Store.Get(ctx, user); err != nil {
			return nil, err
		}
		if user.Service {
			return nil, bcode.ErrServiceAccountSignIn
		}
		return user, nil
	}
	klog.Infof("user %q created, with no roles, for a service key acting as them", username)
	return user, nil
}
