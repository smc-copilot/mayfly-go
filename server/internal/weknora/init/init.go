package init

import (
	"context"
	"time"

	casdoorapi "mayfly-go/internal/casdoor/api"
	casdoorapp "mayfly-go/internal/casdoor/application"
	"mayfly-go/internal/pkg/config"
	"mayfly-go/internal/weknora/api"
	"mayfly-go/internal/weknora/application"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/infra/adapters"
	"mayfly-go/internal/weknora/infra/persistence"
	"mayfly-go/internal/weknora/infra/remote"
	"mayfly-go/pkg/gormx"
	"mayfly-go/pkg/ioc"
	"mayfly-go/pkg/logx"
	"mayfly-go/pkg/starter"
	"mayfly-go/pkg/taskx"
)

func init() {
	starter.AddInitIocFunc(func() {
		s := &application.Service{
			Store: persistence.New(gormx.DB), Host: adapters.HostAccess{}, Secrets: adapters.Secrets{Config: config.Conf.Aes},
			Directory: adapters.Directory{Manager: func() *casdoorapp.ServiceManager { return ioc.Get[*casdoorapi.ServiceAPI]().Manager }},
			Remote:    func(base string) (integration.Remote, error) { return remote.New(base) },
		}
		ioc.Register(&api.API{Service: s})
	})
	starter.AddInitFunc(func() {
		s := ioc.Get[*api.API]().Service
		err := taskx.BindCronTaskWithLock("weknora-instance-check", "0 */2 * * * *", 2*time.Minute, true, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
			defer cancel()
			if err := s.CollectDue(ctx); err != nil {
				logx.ErrorTrace("weknora instance checks", err)
			}
		})
		if err != nil {
			logx.ErrorTrace("register weknora instance checks", err)
		}
	})
}
